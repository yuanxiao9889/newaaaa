package controller

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/hex"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"strings"
	"sync"
	"time"
)

type agentTicket struct {
	ID, Digest, Kind, Path, Device string
	User, Token                    int
	Until                          int64
}

func (s *agentStore) device(c *gin.Context) string {
	raw := c.GetHeader("X-Canvas-Installation")
	c.Request.Header.Del("X-Canvas-Installation")
	if s == nil || len(raw) != 64 {
		return ""
	}
	hash := agentHash([]byte(raw))
	if !s.devices[hash] {
		return ""
	}
	return hash
}

// The old assistant namespace can carry tool proposals. Canvas tasks may
// recover final text or one allowlisted reader proposal. Neither authorizes tool execution.
func validTextReceipt(t agentTicket) bool {
	if len(t.ID) != 74 || !model.ValidTransferRequestKey(t.ID) {
		return false
	}
	if strings.HasPrefix(t.ID, "assistant-") {
		return t.Kind == "control" || t.Kind == "source"
	}
	hash, ok := strings.CutPrefix(t.ID, "canvas-v1-")
	if !ok || (t.Kind != "source" && !mediaReader(t.Kind)) {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil && strings.ToLower(hash) == hash
}

func AuthorizeAgent(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	s := agents
	device := s.device(c)
	if device == "" {
		c.AbortWithStatus(403)
		return
	}
	if !s.available() {
		c.AbortWithStatus(503)
		return
	}
	var t agentTicket
	if c.Request.ContentLength < 0 || c.Request.ContentLength > 2048 || common.DecodeJson(c.Request.Body, &t) != nil ||
		!validTextReceipt(t) || (t.Path != "/v1/responses" && t.Path != "/v1/chat/completions") {
		c.AbortWithStatus(400)
		return
	}
	if b, err := hex.DecodeString(t.Digest); err != nil || len(b) != 32 {
		c.AbortWithStatus(400)
		return
	}
	t.User, t.Token, t.Device, t.Until = c.GetInt("id"), c.GetInt("token_id"), device, time.Now().Unix()+60
	data, err := common.Marshal(t)
	if err != nil {
		c.AbortWithStatus(500)
		return
	}
	c.JSON(200, gin.H{"ticket": base64.RawURLEncoding.EncodeToString(append(data, s.mac(data)...))})
}
func (s *agentStore) verify(c *gin.Context, raw string) (agentTicket, bool) {
	var t agentTicket
	if s == nil || len(raw) > 2048 || c.Request.Method != "POST" || c.Request.URL.RawQuery != "" {
		return t, false
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) <= 32 {
		return t, false
	}
	data, signature := b[:len(b)-32], b[len(b)-32:]
	if !hmac.Equal(signature, s.mac(data)) || common.Unmarshal(data, &t) != nil || !validTextReceipt(t) || !s.devices[t.Device] ||
		t.User != c.GetInt("id") || t.Token != c.GetInt("token_id") || t.Path != c.Request.URL.Path || t.Until <= time.Now().Unix() {
		return t, false
	}
	body, err := common.GetBodyStorage(c)
	if err != nil {
		return t, false
	}
	content, err := body.Bytes()
	if err != nil || agentHash(content) != t.Digest {
		return t, false
	}
	v := gjson.ParseBytes(content)
	if !v.Get("stream").Bool() || v.Get("background").Bool() || v.Get("async").Bool() || service.IsMediaTaskRequest(c) {
		return t, false
	}
	for _, key := range []string{"image_generation", "video_generation", "image_task", "video_task", "functions", "modalities", "extra_body"} {
		if v.Get(key).Exists() {
			return t, false
		}
	}
	tools := v.Get("tools").Array()
	if mediaReader(t.Kind) {
		return t, validReaderRequest(t, v)
	}
	if t.Kind == "source" {
		return t, len(tools) == 0
	}
	return t, len(tools) == 1 && tools[0].Get("type").String() == "function" && (tools[0].Get("name").String() == "assistant_control" || tools[0].Get("function.name").String() == "assistant_control")
}

type agentRun struct {
	uid              int
	cancel           context.CancelFunc
	offline, stopped bool
	timer            *time.Timer
}

func AgentTextGuard(c *gin.Context) {
	raw := c.GetHeader("X-Canvas-Receipt")
	c.Request.Header.Del("X-Canvas-Receipt")
	c.Request.Header.Del("X-Canvas-Installation")
	if raw == "" {
		if strings.HasPrefix(c.GetHeader("Idempotency-Key"), "canvas-a1-canvas-v1-") {
			c.AbortWithStatus(403)
			return
		}
		c.Next()
		return
	}
	s := agents
	t, valid := s.verify(c, raw)
	key := c.GetHeader("Idempotency-Key")
	if !valid || ((key != "" || strings.HasPrefix(t.ID, "canvas-v1-")) && key != "canvas-a1-"+t.ID) {
		c.AbortWithStatus(403)
		return
	}
	c.Request.Header.Del("Idempotency-Key")
	r := model.AgentReceipt{UserID: t.User, TokenID: t.Token, RequestKey: t.ID, Device: t.Device, Digest: t.Digest, Execution: c.GetString(common.RequestIdKey), State: "running", Billing: "pending"}
	if r.Execution == "" {
		c.AbortWithStatus(503)
		return
	}
	owner, err := r.Claim()
	if err != nil {
		c.AbortWithStatus(503)
		return
	}
	if !owner {
		c.AbortWithStatusJSON(409, gin.H{"id": t.ID, "state": "query_original"})
		return
	}
	c.Set("agent_receipt", true)
	c.Set("agent_billing", "review")
	c.Header("X-Canvas-Execution", r.Execution)
	original := c.Request
	parent := original.Context()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Minute)
	defer cancel()
	c.Request = original.WithContext(ctx)
	run := &agentRun{uid: t.User, cancel: cancel}
	s.mu.Lock()
	s.active[r.Execution] = run
	s.reserved += agentLimit
	s.mu.Unlock()
	var once sync.Once
	detach := func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.active[r.Execution] != run {
				return
			}
			count := 0
			for _, v := range s.active {
				if v.offline && v.uid == t.User {
					count++
				}
			}
			if count >= 2 || s.offline >= 10 {
				cancel()
				return
			}
			s.offline++
			run.offline = true
			run.timer = time.AfterFunc(120*time.Second, cancel)
		})
	}
	stop := context.AfterFunc(parent, detach)
	w := &agentWriter{ResponseWriter: c.Writer, detach: detach, stream: agentStream{kind: t.Kind}}
	c.Writer = w
	returned := false
	defer func() {
		stop()
		c.Writer = w.ResponseWriter
		c.Request = original
		s.mu.Lock()
		delete(s.active, r.Execution)
		if run.offline {
			s.offline--
			run.timer.Stop()
		}
		stopped := run.stopped
		s.mu.Unlock()
		state := "unknown"
		var n int64
		w.mu.Lock()
		result, ok := w.stream.result(t.Kind)
		w.mu.Unlock()
		switch {
		case stopped:
			state = "cancelled"
		case !returned:
			state = "unknown"
		case w.Status() >= 400 && w.Status() < 500:
			state = "rejected"
		case w.Status() >= 500:
			state = "failed"
		case ok:
			if size, saveErr := s.save(&r, result); saveErr == nil {
				state = "completed"
				n = size
			} else {
				state = "unavailable"
			}
		case w.stream.oversize:
			state = "unavailable"
		}
		if err := r.Finish(state, c.GetString("agent_billing"), c.GetInt("agent_quota"), n); err != nil {
			common.SysError("Agent receipt persistence failed")
		}
		s.mu.Lock()
		s.reserved -= agentLimit
		s.mu.Unlock()
	}()
	c.Next()
	returned = true
}
func AgentControl(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	s := agents
	id := c.Param("key")
	device := s.device(c)
	if device == "" || !validTextReceipt(agentTicket{ID: id, Kind: "source"}) {
		c.AbortWithStatus(403)
		return
	}
	uid := c.GetInt("id")
	if c.Request.Method == "GET" {
		poll, retry := service.BeginReceiptPoll(uid, id)
		if retry > 0 {
			c.AbortWithStatus(429)
			return
		}
		defer poll.Finish(false)
	}
	r, err := model.AgentLookup(uid, id)
	if err != nil {
		c.AbortWithStatus(503)
		return
	}
	if r == nil {
		c.JSON(200, gin.H{"id": id, "state": "unknown"})
		return
	}
	if r.Device != device || r.TokenID != c.GetInt("token_id") {
		c.AbortWithStatus(403)
		return
	}
	if r.State == "running" && c.Request.Method == "POST" && strings.HasSuffix(c.FullPath(), "/ack") {
		if r.Ack() != nil {
			c.AbortWithStatus(503)
			return
		}
		c.JSON(200, gin.H{"id": id, "state": "acknowledged"})
		return
	}
	state := r.State
	if state == "running" {
		s.mu.Lock()
		active := s.active[r.Execution]
		if active != nil && strings.HasSuffix(c.FullPath(), "/cancel") {
			active.stopped = true
			active.cancel()
		}
		s.mu.Unlock()
		if active == nil && r.CreatedAt < time.Now().Unix()-2 {
			state = "unknown"
		}
	}
	if state == "completed" && r.ExpiresAt <= time.Now().Unix() {
		state = "expired"
	}
	reply := gin.H{"id": id, "state": state, "execution": r.Execution, "billing": r.Billing}
	if state == "completed" {
		if c.Request.Method == "GET" {
			if result, err := s.load(r); err == nil {
				reply["result"] = result
			} else {
				reply["state"] = "unavailable"
			}
		} else if strings.HasSuffix(c.FullPath(), "/ack") {
			if r.Ack() != nil {
				c.AbortWithStatus(503)
				return
			}
		}
	}
	c.JSON(200, reply)
}
