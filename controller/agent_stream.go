package controller

import (
	"bytes"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"net/http"
	"strings"
	"sync"
)

type agentResult struct {
	Calls     []readerCall `json:"calls,omitempty"`
	Kind      string       `json:"kind"`
	Text      string       `json:"text"`
	Arguments string       `json:"arguments,omitempty"`
}
type agentWriter struct {
	gin.ResponseWriter
	mu     sync.Mutex
	stream agentStream
	lost   bool
	detach func()
}

// FlushWriter unwraps Gin to inspect TCP flush failures. For protected streams
// only, a broken downstream ends the subscription, not the model reader.
func (w *agentWriter) FlushError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lost {
		return nil
	}
	var under http.ResponseWriter = w.ResponseWriter
	for range 12 {
		if f, ok := under.(interface{ FlushError() error }); ok {
			if err := f.FlushError(); err != nil {
				w.lost = true
				w.detach()
			}
			break
		}
		u, ok := under.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		under = u.Unwrap()
	}
	return nil
}
func (w *agentWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *agentWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stream.push(b)
	if !w.lost {
		n, err := w.ResponseWriter.Write(b)
		if err != nil || n != len(b) {
			w.lost = true
			w.detach()
		}
	}
	return len(b), nil
}
func (w *agentWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *agentWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.lost {
		w.ResponseWriter.Flush()
	}
}

type agentStream struct {
	kind                string
	reader              *readerCall
	pendingReader       bool
	buf                 []byte
	text, args, name    strings.Builder
	id                  string
	done, bad, oversize bool
}

func (s *agentStream) push(b []byte) {
	if s.bad {
		return
	}
	for len(b) > 0 {
		n := bytes.IndexByte(b, '\n')
		if n < 0 {
			n = len(b)
		}
		if len(s.buf)+n > 2*agentLimit {
			s.bad = true
			s.oversize = true
			return
		}
		s.buf = append(s.buf, b[:n]...)
		if n == len(b) {
			return
		}
		s.line(bytes.TrimSpace(s.buf))
		s.buf = s.buf[:0]
		b = b[n+1:]
		if s.text.Len()+s.args.Len()+s.name.Len() > agentLimit {
			s.bad = true
			s.oversize = true
			return
		}
	}
}
func (s *agentStream) line(line []byte) {
	if !bytes.HasPrefix(line, []byte("data:")) {
		return
	}
	data := bytes.TrimSpace(line[5:])
	if bytes.Equal(data, []byte("[DONE]")) || len(data) == 0 {
		return
	}
	if !gjson.ValidBytes(data) {
		s.bad = true
		return
	}
	v := gjson.ParseBytes(data)
	if e := v.Get("error"); e.Exists() && e.Type != gjson.Null {
		s.bad = true
		return
	}
	if choices := v.Get("choices"); choices.Exists() {
		if mediaReader(s.kind) {
			s.bad = true
			return
		}
		if len(choices.Array()) == 0 {
			return
		}
		if len(choices.Array()) != 1 || s.done {
			s.bad = true
			return
		}
		ch := choices.Array()[0]
		d := ch.Get("delta")
		if !d.Exists() {
			d = ch.Get("message")
		}
		if d.Get("refusal").String() != "" {
			s.bad = true
		}
		s.text.WriteString(d.Get("content").String())
		for _, item := range d.Get("tool_calls").Array() {
			if item.Get("index").Int() != 0 || !s.same(item.Get("id").String()) {
				s.bad = true
				return
			}
			s.name.WriteString(item.Get("function.name").String())
			s.args.WriteString(item.Get("function.arguments").String())
		}
		switch ch.Get("finish_reason").String() {
		case "stop", "tool_calls":
			s.done = true
		case "":
		default:
			s.bad = true
		}
		return
	}
	switch v.Get("type").String() {
	case "response.output_text.delta":
		s.text.WriteString(v.Get("delta").String())
	case "response.function_call_arguments.delta":
		if !s.same(v.Get("item_id").String()) {
			s.bad = true
			return
		}
		s.args.WriteString(v.Get("delta").String())
	case "response.output_item.added", "response.output_item.done":
		if item := v.Get("item"); item.Get("type").String() == "function_call" {
			s.full(item)
			if mediaReader(s.kind) {
				s.pendingReader = true
				if v.Get("type").String() == "response.output_item.done" {
					s.captureReader(item)
				}
			}
		}
	case "response.failed", "response.incomplete", "error", "response.refusal.delta":
		s.bad = true
	case "response.completed":
		r := v.Get("response")
		if s.done || !r.Exists() || r.Get("status").String() != "" && r.Get("status").String() != "completed" || r.Get("error.message").Exists() {
			s.bad = true
			return
		}
		var text strings.Builder
		calls := 0
		for _, item := range r.Get("output").Array() {
			if item.Get("type").String() == "function_call" {
				calls++
				s.full(item)
				if mediaReader(s.kind) {
					s.captureReader(item)
				}
			}
			for _, piece := range item.Get("content").Array() {
				switch piece.Get("type").String() {
				case "refusal":
					s.bad = true
				case "output_text":
					text.WriteString(piece.Get("text").String())
				}
			}
		}
		if calls > 1 || mediaReader(s.kind) && s.pendingReader && len(r.Get("output").Array()) > 0 && calls == 0 {
			s.bad = true
		}
		if text.Len() > 0 {
			if !strings.HasPrefix(text.String(), s.text.String()) {
				s.bad = true
			}
			s.text.Reset()
			s.text.WriteString(text.String())
		}
		s.done = true
	}
}
func (s *agentStream) same(id string) bool {
	if id == "" {
		return true
	}
	if s.id == "" {
		s.id = id
	}
	return s.id == id
}
func (s *agentStream) full(item gjson.Result) {
	name, args := item.Get("name").String(), item.Get("arguments").String()
	if !s.same(item.Get("id").String()) || s.name.Len() > 0 && s.name.String() != name || !strings.HasPrefix(args, s.args.String()) {
		s.bad = true
		return
	}
	s.name.Reset()
	s.name.WriteString(name)
	s.args.Reset()
	s.args.WriteString(args)
}
func (s *agentStream) result(kind string) (agentResult, bool) {
	if len(s.buf) > 0 {
		s.line(bytes.TrimSpace(s.buf))
	}
	result := agentResult{Kind: kind, Text: s.text.String(), Arguments: s.args.String()}
	if !s.done || s.bad || strings.HasPrefix(strings.TrimSpace(result.Text), "[error:") {
		return agentResult{}, false
	}
	if mediaReader(kind) {
		if s.reader != nil && s.reader.Name == kind && s.reader.Arguments == result.Arguments && s.name.String() == kind {
			result.Calls = []readerCall{*s.reader}
			result.Arguments = ""
			return result, true
		}
		if s.pendingReader || s.reader != nil {
			return agentResult{}, false
		}
	}
	if s.name.Len() == 0 && s.args.Len() == 0 && s.id == "" {
		return result, strings.TrimSpace(result.Text) != ""
	}
	if kind != "control" || s.name.String() != "assistant_control" || !gjson.Valid(result.Arguments) {
		return agentResult{}, false
	}
	args := gjson.Parse(result.Arguments)
	action := args.Get("action")
	if args.Get("reply").Exists() || !action.Exists() || action.Type != gjson.Null &&
		(action.Get("command").Type != gjson.String || !action.Get("payload").IsObject()) {
		return agentResult{}, false
	}
	for _, key := range []string{"plan", "blocks"} {
		if a := args.Get(key); a.Exists() {
			if !a.IsArray() {
				return agentResult{}, false
			}
			for _, v := range a.Array() {
				if key == "plan" && v.Type != gjson.String || key == "blocks" && !v.IsObject() {
					return agentResult{}, false
				}
			}
		}
	}
	return result, true
}
