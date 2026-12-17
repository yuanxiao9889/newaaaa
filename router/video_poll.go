package router

import (
	"container/list"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type videoPollKey struct {
	user, token int
	versioned   bool
	task        string
}

type videoPollWindow struct {
	key         videoPollKey
	first, last time.Time
	reads       int
}

type videoPollGate struct {
	mu      sync.Mutex
	entries map[videoPollKey]*list.Element
	order   list.List
	now     func() time.Time
}

var videoPolls = videoPollGate{now: time.Now, entries: make(map[videoPollKey]*list.Element)}

// Record only successful historic status reads. Never cache the result itself
// or apply backpressure to the ticket, content or submission routes.
func (g *videoPollGate) guard(c *gin.Context) {
	// Separate upgraded clients so a legacy retry loop cannot block a manual
	// recovery on another device. The user agent never grants access.
	key := videoPollKey{user: c.GetInt("id"), token: c.GetInt("token_id"), task: c.Param("task_id"),
		versioned: strings.HasPrefix(c.Request.UserAgent(), "OOpii/")}
	if wait := g.retryAfter(key, g.now()); wait > 0 {
		c.Header("Retry-After", strconv.Itoa(wait))
		c.Header("Cache-Control", "private, no-store")
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "video_poll_cooldown", "type": "rate_limit_error", "message": "Please wait before checking this video again."}})
		return
	}
	c.Next()
	now := g.now()
	completed := c.GetInt64("video_completed_at")
	historic := completed > 0 && completed <= now.Add(-24*time.Hour).Unix()
	// Updated clients already pause overdue pending work, and may still
	// check the original status manually without a false completion.
	legacyReview := !key.versioned && c.GetBool("video_poll_review")
	g.record(key, now, c.Writer.Status() == http.StatusOK && (historic || legacyReview))
}

func (g *videoPollGate) retryAfter(key videoPollKey, now time.Time) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.entries[key]; e != nil {
		w := e.Value.(*videoPollWindow)
		// Rejected reads never extend the cooldown.
		if age := now.Sub(w.last); w.reads >= 20 && age >= 0 && age < time.Minute {
			return 60 - int(age/time.Second)
		}
	}
	return 0
}

func (g *videoPollGate) record(key videoPollKey, now time.Time, historic bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.entries[key]
	if !historic {
		if e != nil {
			g.order.Remove(e)
			delete(g.entries, key)
		}
		return
	}
	if e == nil {
		if len(g.entries) >= 8192 {
			old := g.order.Remove(g.order.Back()).(*videoPollWindow)
			delete(g.entries, old.key)
		}
		e = g.order.PushFront(&videoPollWindow{key: key, first: now})
		g.entries[key] = e
	}
	g.order.MoveToFront(e)
	w := e.Value.(*videoPollWindow)
	if now.Before(w.last) || now.Sub(w.last) >= 2*time.Minute || (w.reads < 20 && now.Sub(w.first) > 3*time.Minute) {
		w.first, w.reads = now, 0
	}
	w.reads = min(w.reads+1, 20)
	w.last = now
}
