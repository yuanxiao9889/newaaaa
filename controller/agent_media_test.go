package controller

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAgentMediaRecovery(t *testing.T) {
	require.Equal(t, 1, agentCapabilities()["canvas_media_version"])
	for _, name := range []string{"video_view", "audio_view"} {
		ticket := agentTicket{Kind: name, Path: "/v1/responses", ID: "canvas-v1-" + strings.Repeat("a", 64)}
		require.True(t, validTextReceipt(ticket))
		orig := `{"model":"gpt-6.3-astra","parallel_tool_calls":false,"tools":[{"type":"function","name":"` + name + `","strict":true}]}`
		require.True(t, validReaderRequest(ticket, gjson.Parse(orig)))
		for _, bad := range []string{strings.Replace(orig, name, "image_generation", 1), strings.Replace(orig, "false", "true", 1), strings.Replace(orig, "astra", "custom", 1)} {
			require.False(t, validReaderRequest(ticket, gjson.Parse(bad)))
		}
		ticket.ID = "assistant-" + strings.Repeat("a", 64)
		require.False(t, validTextReceipt(ticket))
		item := `{"type":"function_call","id":"i","call_id":"a","name":"` + name + `","arguments":"{\"start\":0,\"end\":1}","status":"completed","output":"PRIVATE"}`
		if name == "video_view" {
			require.False(t, validViewArgs(`{"start":0,"end":1}`, name))
			item = strings.Replace(item, `\"start\":0`, `\"mode\":\"frames\",\"fps\":1,\"start\":0`, 1)
		}
		done := func(it string) string {
			return `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning","encrypted_content":"PRIVATE"},` + it + `]}}` + "\n"
		}
		s := agentStream{kind: name}
		for _, b := range []byte(`data: {"type":"response.output_item.done","item":` + item + "}\n" + done(item)) {
			s.push([]byte{b})
		}
		result, ok := s.result(name)
		require.True(t, ok)
		require.Len(t, result.Calls, 1)
		raw, err := common.Marshal(result)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "PRIVATE")
		require.Empty(t, result.Arguments)
		for _, bad := range []string{strings.Replace(item, "completed", "incomplete", 1), strings.Replace(item, "start", "unknown", 1), strings.Replace(item, name, "other", 1), strings.Replace(item, "1}", "1", 1), item + "," + item} {
			stream := agentStream{kind: name}
			stream.push([]byte(done(bad)))
			_, ok = stream.result(name)
			require.False(t, ok, bad)
		}
		last := agentStream{kind: name}
		last.push([]byte(done(`{"type":"message","content":[{"type":"output_text","text":"two scenes"}]}`)))
		r, ok := last.result(name)
		require.True(t, ok)
		require.Equal(t, "two scenes", r.Text)
	}
}
