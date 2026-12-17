package service

import (
	"container/list"
	"sync"
	"time"
)

// Only admission history is cached. A stale not_registered response could
// authorize another submission, so every 200 still comes from a fresh read.
type receiptIdentity struct {
	user int
	key  string
}

type receiptWindow struct {
	id       receiptIdentity
	misses   int
	lastRead time.Time
}

type receiptGate struct {
	mu      sync.Mutex
	entries map[receiptIdentity]*list.Element
	order   list.List
	limit   int
}

var receiptReads = receiptGate{entries: make(map[receiptIdentity]*list.Element), limit: 16384}

func (g *receiptGate) remove(e *list.Element) {
	delete(g.entries, e.Value.(*receiptWindow).id)
	g.order.Remove(e)
}

// The first six inconclusive reads pass, including the normal recovery
// schedule. Suppressed polls never extend the cooldown.
func (g *receiptGate) begin(id receiptIdentity, now time.Time) (*receiptWindow, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.entries[id]
	if e == nil {
		if len(g.entries) >= g.limit {
			g.remove(g.order.Back())
		}
		e = g.order.PushFront(&receiptWindow{id: id})
		g.entries[id] = e
	}
	w := e.Value.(*receiptWindow)
	age := now.Sub(w.lastRead)
	if age >= 2*time.Minute || age < 0 {
		w.misses = 0
	}
	if w.misses >= 6 && age < 30*time.Second {
		return nil, 30 - int(age/time.Second)
	}
	g.order.MoveToFront(e)
	w.lastRead = now
	return w, 0
}

// ReceiptPoll scopes a read to the authenticated account and original key.
// Calling Finish on an evicted or invalidated window is harmless.
type ReceiptPoll struct{ window *receiptWindow }

func BeginReceiptPoll(user int, key string) (ReceiptPoll, int) {
	w, retry := receiptReads.begin(receiptIdentity{user, key}, time.Now())
	return ReceiptPoll{w}, retry
}

func (p ReceiptPoll) Finish(inconclusive bool) {
	g := &receiptReads
	g.mu.Lock()
	defer g.mu.Unlock()
	w := p.window
	if w == nil {
		return
	}
	e := g.entries[w.id]
	if e == nil || e.Value != w {
		return
	}
	if !inconclusive {
		g.remove(e)
	} else if w.misses < 6 {
		w.misses++
	}
}

func ResetReceiptPoll(user int, key string) {
	g := &receiptReads
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.entries[receiptIdentity{user, key}]; e != nil {
		g.remove(e)
	}
}
