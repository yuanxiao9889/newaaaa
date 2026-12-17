package controller

import (
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// Only compact client-executed reader instructions may cross a restart.
// Never persist an input item, tool output, reasoning or an entire SSE event.
type readerCall struct {
	Type      string `json:"type"`
	Name      string `json:"name"`
	ID        string `json:"call_id"`
	Arguments string `json:"arguments"`
}

func mediaReader(kind string) bool { return kind == "video_view" || kind == "audio_view" }

func validReaderRequest(t agentTicket, v gjson.Result) bool {
	tools := v.Get("tools")
	if t.Path != "/v1/responses" || v.Get("model").String() != "gpt-6.3-astra" || !tools.IsArray() || len(tools.Array()) != 1 {
		return false
	}
	tool := tools.Array()[0]
	return mediaReader(t.Kind) && tool.Get("type").String() == "function" && tool.Get("name").String() == t.Kind &&
		tool.Get("strict").Type == gjson.True && !tool.Get("function").Exists() && v.Get("parallel_tool_calls").Type == gjson.False
}

func validViewArgs(raw, kind string) bool {
	if len(raw) > 2048 || !gjson.Valid(raw) {
		return false
	}
	v := gjson.Parse(raw)
	if !v.IsObject() || v.Get("start").Type != gjson.Number || v.Get("end").Type != gjson.Number ||
		v.Get("start").Float() < 0 || v.Get("end").Float() <= v.Get("start").Float() {
		return false
	}
	seen := map[string]bool{}
	ok := true
	v.ForEach(func(k, val gjson.Result) bool {
		key := k.String()
		if seen[key] {
			ok = false
			return false
		}
		seen[key] = true
		switch key {
		case "start", "end":
			ok = val.Type == gjson.Number
		case "clip":
			i, err := strconv.Atoi(strings.TrimPrefix(val.String(), "clip_"))
			ok = err == nil && i > 0 && i <= 16 && val.String() == "clip_"+strconv.Itoa(i)
		case "fps":
			ok = kind == "video_view" && val.Type == gjson.Number && val.Float() >= 0.05 && val.Float() <= 24
		case "mode":
			ok = kind == "video_view" && (val.String() == "frames" || val.String() == "transcript" || val.String() == "frames_and_transcript")
		default:
			ok = false
		}
		return ok
	})
	return ok && (kind == "audio_view" || (kind == "video_view" && seen["mode"] && seen["fps"]))
}
func (s *agentStream) captureReader(item gjson.Result) {
	id, name, args := item.Get("call_id"), item.Get("name"), item.Get("arguments")
	status := item.Get("status")
	if id.Type != gjson.String || strings.TrimSpace(id.String()) == "" || len(id.String()) > 256 || name.String() != s.kind ||
		(status.Exists() && status.String() != "completed") || args.Type != gjson.String || !validViewArgs(args.String(), s.kind) {
		s.bad = true
		return
	}
	call := readerCall{"function_call", s.kind, id.String(), args.String()}
	if s.reader != nil && *s.reader != call {
		s.bad = true
		return
	}
	s.reader = &call
}
