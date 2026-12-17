package plugins_test

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJieAPISuno(t *testing.T) {
	source, err := builtinplugins.Source("jieapi-suno")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "jieapi-suno"})
	require.NoError(t, err)
	require.NoError(t, jsplugin.ValidateV1Meta(plugin.Meta))
	ctx := map[string]any{"baseUrl": "https://jieapi.com", "apiKey": "fixture-key", "action": "music", "taskId": "upstream-1",
		"requestBody": map[string]any{"mv": "chirp-crow", "prompt": "[Verse] Hello", "tags": "pop", "make_instrumental": false}}
	request, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://jieapi.com/suno/submit/music", alibabaObject(t, request)["url"])
	for version, want := range map[string]string{
		"chirp-crow": "chirp-v5", "chirp-bluejay": "chirp-v4-5-plus", "chirp-auk": "chirp-v4-5",
		"chirp-v4": "chirp-v4", "chirp-v3.5": "chirp-v3-5", "chirp-v3.0": "chirp-v3-0",
	} {
		ctx["requestBody"] = map[string]any{"mv": version, "gpt_description_prompt": "piano", "make_instrumental": false}
		submit, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"mv": want, "gpt_description_prompt": "piano", "make_instrumental": false}, alibabaObject(t, submit)["body"])
	}
	query, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "GET", alibabaObject(t, query)["method"])
	assert.Equal(t, "https://jieapi.com/suno/fetch/upstream-1", alibabaObject(t, query)["url"])
	_, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"code": "success", "data": "../invalid"}})
	require.Error(t, err)
	clips := []any{map[string]any{"id": "clip-1", "audio_url": "https://cdn.example/a.mp3"}, map[string]any{"id": "clip-2", "audio_url": "https://cdn.example/b.mp3"}}
	result, err := plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"code": "success", "data": map[string]any{"task_id": "upstream-1", "status": "SUCCESS", "data": clips}})
	require.NoError(t, err)
	assert.Equal(t, "SUCCESS", alibabaObject(t, result)["status"])
	_, err = plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"code": "success", "data": map[string]any{"task_id": "other", "status": "SUCCESS", "data": clips}})
	require.Error(t, err)
	usage, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", ctx, result, clips)
	require.NoError(t, err)
	assert.EqualValues(t, 2, alibabaObject(t, usage)["clips"])
	task := map[string]any{"status": "SUCCESS", "data": clips}
	artifacts, err := plugin.Engine.Call(t.Context(), "listArtifacts", task)
	require.NoError(t, err)
	list := artifacts.([]any)
	require.Len(t, list, 2)
	task["artifactKey"] = alibabaObject(t, list[1])["key"]
	task["clientRequest"] = map[string]any{"method": "GET"}
	content, err := plugin.Engine.Call(t.Context(), "buildContentRequest", task)
	require.NoError(t, err)
	assert.Equal(t, true, alibabaObject(t, content)["credentialless"])
	assert.Equal(t, "https://cdn.example/b.mp3", alibabaObject(t, content)["url"])
	assert.NotContains(t, alibabaObject(t, content), "headers")

	// Polling stores the upstream response envelope, not the parsed clip list.
	task["data"] = map[string]any{"code": "success", "data": map[string]any{"task_id": "upstream-1", "status": "SUCCESS", "data": clips}}
	persisted, err := plugin.Engine.Call(t.Context(), "listArtifacts", task)
	require.NoError(t, err)
	assert.Equal(t, artifacts, persisted)
	download, err := plugin.Engine.Call(t.Context(), "buildContentRequest", task)
	require.NoError(t, err)
	assert.Equal(t, content, download)
	task["artifactKey"] = "audio-invalid"
	_, err = plugin.Engine.Call(t.Context(), "buildContentRequest", task)
	require.Error(t, err)

	// The original public task and its signed artifact keys outlive the channel split.
	task["data"] = map[string]any{"code": 200, "data": map[string]any{
		"state": "success", "resultJson": `{"code":200,"data":[{"audio_url":"https://cdn.example/old.mp3"}]}`,
	}}
	legacy, err := plugin.Engine.Call(t.Context(), "listArtifacts", task)
	require.NoError(t, err)
	require.Len(t, legacy, 1)
	task["artifactKey"] = alibabaObject(t, legacy.([]any)[0])["key"]
	download, err = plugin.Engine.Call(t.Context(), "buildContentRequest", task)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example/old.mp3", alibabaObject(t, download)["url"])
	ctx["requestBody"] = map[string]any{"mv": "chirp-crow", "prompt": "Hello", "max_mode": true}
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err)
}

func TestJieAPISunoV6(t *testing.T) {
	source, err := builtinplugins.Source("jieapi-suno")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "jieapi-suno"})
	require.NoError(t, err)
	decode := func(input map[string]any) (any, error) {
		return plugin.Engine.CallMember(t.Context(), "native", "submit", map[string]any{
			"params": map[string]any{"action": "music"}, "body": map[string]any{"kind": "json", "value": input},
		})
	}
	for _, input := range []map[string]any{
		{"model": "suno-v6", "prompt": "Hello"},
		{"mv": "chirp-v6", "prompt": "Hello"},
		{"model": "suno-v6", "mv": "chirp-v6", "max_mode": false, "prompt": "Hello"},
	} {
		value, err := decode(input)
		require.NoError(t, err)
		intent := alibabaObject(t, value)
		require.Equal(t, "suno-v6", intent["model"])
		ctx := map[string]any{"baseUrl": "https://jieapi.com", "apiKey": "fixture", "action": intent["action"], "model": intent["model"], "requestBody": intent["requestBody"]}
		req, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"mv": "chirp-v6", "prompt": "Hello", "make_instrumental": false}, alibabaObject(t, req)["body"])
		ctx["usagePurpose"] = "billing_ratios"
		ratios, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
		require.NoError(t, err)
		assert.Nil(t, ratios)
		ctx["baseUrl"] = "http://pidoi-suno-submit:8080"
		ctx["publicTaskId"] = "task_test"
		_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.Error(t, err)
	}
	for _, input := range []map[string]any{
		{"model": "suno-v6", "mv": "chirp-crow", "prompt": "Hello"},
		{"model": "suno_music", "mv": "chirp-v6", "prompt": "Hello"},
		{"model": "suno-v6", "max_mode": true, "prompt": "Hello"},
	} {
		_, err = decode(input)
		require.Error(t, err)
	}
}

func TestPidoiSuno(t *testing.T) {
	source, err := builtinplugins.Source("jieapi-suno")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "jieapi-suno"})
	require.NoError(t, err)
	require.NoError(t, jsplugin.ValidateV1Meta(plugin.Meta))
	call := func(hook string, args ...any) map[string]any {
		t.Helper()
		value, err := plugin.Engine.Call(t.Context(), hook, args...)
		require.NoError(t, err)
		return alibabaObject(t, value)
	}
	ctx := map[string]any{"baseUrl": "http://pidoi-suno-submit:8080", "apiKey": "fixture", "action": "music", "publicTaskId": "task_local", "taskId": "task_remote"}
	input := map[string]any{"mv": "chirp-crow", "gpt_description_prompt": "piano", "make_instrumental": false}
	ctx["requestBody"] = input
	request := call("buildSubmitRequest", ctx)
	assert.Equal(t, "task_local", alibabaObject(t, request["headers"])["Idempotency-Key"])
	assert.Equal(t, map[string]any{"model": "suno", "mode": "simple", "prompt": "piano", "instrumental": false}, request["body"])
	input["tags"] = "pop"
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err)
	delete(input, "gpt_description_prompt")
	input["prompt"] = "Hello"
	assert.Equal(t, map[string]any{"model": "suno", "mode": "advanced", "lyrics": "Hello", "tags": "pop", "instrumental": false}, call("buildSubmitRequest", ctx)["body"])
	input["make_instrumental"] = true
	assert.NotContains(t, call("buildSubmitRequest", ctx)["body"], "lyrics")
	input["tags"] = strings.Repeat("歌", 1001)
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err)
	assert.Equal(t, "task_remote", call("parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"task_id": "task_remote"}})["taskId"])
	assert.Equal(t, "https://pidoi.com/v1/audio/generations/task_remote", call("buildQueryRequest", ctx)["url"])
	for status, want := range map[string]string{"queued": "QUEUED", "in_progress": "IN_PROGRESS", "completed": "UNKNOWN", "failed": "FAILURE", "other": "UNKNOWN"} {
		assert.Equal(t, want, call("parseTaskResult", ctx, map[string]any{"id": "task_remote", "status": status})["status"])
	}
	clip := func(index int, status string) any {
		return map[string]any{"index": index, "status": status, "mp3_url": "https://untrusted.invalid"}
	}
	body := map[string]any{"id": "task_remote", "status": "completed", "audios": []any{clip(0, "completed"), clip(1, "failed"), clip(2, "completed"), clip(2, "completed"), clip(-1, "completed")}}
	result := call("parseTaskResult", ctx, body)
	require.Equal(t, "SUCCESS", result["status"])
	assert.EqualValues(t, 1, call("extractUsage", ctx)["clips"])
	assert.EqualValues(t, 1, call("extractUsageOnComplete", ctx, result, body)["clips"])
	ctx["status"] = "SUCCESS"
	ctx["data"] = body
	artifacts, err := plugin.Engine.Call(t.Context(), "listArtifacts", ctx)
	require.NoError(t, err)
	require.Len(t, artifacts, 2)
	ctx["artifactKey"] = "audio-2"
	ctx["clientRequest"] = map[string]any{"method": "GET"}
	ctx["upstreamTaskId"] = "task_remote"
	content := call("buildContentRequest", ctx)
	assert.Equal(t, "https://pidoi.com/v1/audio/generations/task_remote/content?index=2&format=mp3", content["url"])
	assert.Equal(t, "Bearer fixture", alibabaObject(t, content["headers"])["Authorization"])
	ctx["artifactKey"] = "audio-1"
	_, err = plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	require.Error(t, err)
	body["id"] = "other"
	assert.Equal(t, "UNKNOWN", call("parseTaskResult", ctx, body)["status"])
}

func TestKieSuno(t *testing.T) {
	source, err := builtinplugins.Source("kie-suno")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "kie-suno"})
	require.NoError(t, err)
	require.NoError(t, jsplugin.ValidateV1Meta(plugin.Meta))
	call := func(hook string, args ...any) map[string]any {
		t.Helper()
		value, err := plugin.Engine.Call(t.Context(), hook, args...)
		require.NoError(t, err)
		return alibabaObject(t, value)
	}
	const expression = `u("mode") == "max" ? tier("max", u("requests") * 1.3) : tier("standard", u("requests") * 0.8)`
	require.NoError(t, billing_setting.SmokeTestTaskExpr(expression, plugin.Meta.UsageSchema))
	ctx := map[string]any{"baseUrl": "http://kie-suno-v61:8080", "apiKey": "fixture", "publicTaskId": "task_local", "taskId": "task_remote"}
	decode := func(input map[string]any) (any, error) {
		return plugin.Engine.CallMember(t.Context(), "native", "submit", map[string]any{"body": map[string]any{"kind": "json", "value": input}})
	}
	for _, tc := range []struct {
		maxMode bool
		want    string
		quota   int
	}{{false, "standard", 400000}, {true, "max", 650000}} {
		decoded, err := decode(map[string]any{"model": "suno-v6.1", "custom_mode": true, "instrumental": true, "title": "Tide", "style": "piano", "max_mode": tc.maxMode})
		require.NoError(t, err)
		intent := alibabaObject(t, decoded)
		assert.Equal(t, "suno-v6.1", intent["model"])
		ctx["requestBody"] = intent["requestBody"]
		req := call("buildSubmitRequest", ctx)
		assert.Equal(t, "http://kie-suno-v61:8080/api/v1/jobs/createTask", req["url"])
		assert.Equal(t, "task_local", alibabaObject(t, req["headers"])["Idempotency-Key"])
		assert.Equal(t, map[string]any{"model": "ai-music-api/generate", "input": map[string]any{"model": "V6_1", "custom_mode": true, "instrumental": true, "title": "Tide", "style": "piano", "max_mode": tc.maxMode}}, req["body"])
		usage := call("extractUsage", ctx)
		assert.Equal(t, tc.want, usage["mode"])
		require.EqualValues(t, 1, usage["requests"])
		usage["requests"] = float64(1)
		r := billingexpr.RequestInput{Usage: usage}
		cost, trace, err := billingexpr.RunExprWithRequest(expression, billingexpr.TokenParams{}, r)
		require.NoError(t, err)
		assert.Equal(t, tc.want, trace.MatchedTier)
		assert.Equal(t, float64(tc.quota), cost*500000)
		snap := &billingexpr.BillingSnapshot{ExprString: expression, ExprVersion: 1, TaskUsageBilling: true, UsageFacts: usage, QuotaPerUnit: 500000, GroupRatio: 1}
		settled, err := billingexpr.ComputeTieredQuotaWithRequest(snap, billingexpr.TokenParams{}, r)
		require.NoError(t, err)
		assert.Equal(t, tc.quota, settled.ActualQuotaAfterGroup)
	}
	input := map[string]any{"model": "suno-v6.1", "prompt": "piano"}
	ctx["requestBody"] = input
	assert.Equal(t, "standard", call("extractUsage", ctx)["mode"])
	for field, value := range map[string]any{"max_mode": true, "metadata": map[string]any{"max_mode": true}, "mode": "max", "title": "title", "model": "suno_music", "instrumental": 0, "prompt": strings.Repeat("x", 3001)} {
		invalid := map[string]any{"model": "suno-v6.1", "prompt": "piano"}
		invalid[field] = value
		_, err = decode(invalid)
		require.Error(t, err, field)
	}
	for _, flag := range []any{"true", 1, nil} {
		input["max_mode"] = flag
		_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.Error(t, err)
	}
	delete(input, "max_mode")
	data := map[string]any{"taskId": "task_remote"}
	body := map[string]any{"code": 200, "data": data}
	assert.Equal(t, "task_remote", call("parseSubmitResponse", ctx, map[string]any{"body": body})["taskId"])
	assert.Equal(t, "https://api.kie.ai/api/v1/jobs/recordInfo?taskId=task_remote", call("buildQueryRequest", ctx)["url"])
	for state, want := range map[string]string{"waiting": "QUEUED", "queuing": "QUEUED", "generating": "IN_PROGRESS", "fail": "FAILURE", "success": "UNKNOWN", "other": "UNKNOWN"} {
		data["state"] = state
		assert.Equal(t, want, call("parseTaskResult", ctx, body)["status"])
	}
	data["state"] = "success"
	for _, invalid := range []string{"{", `{"resultUrls":[]}`, `{"resultUrls":["http://bad.invalid/a"]}`} {
		data["resultJson"] = invalid
		assert.Equal(t, "UNKNOWN", call("parseTaskResult", ctx, body)["status"])
	}
	data["resultJson"] = `{"resultUrls":["https://cdn.example/a.mp3","https://cdn.example/b.mp3"]}`
	assert.Equal(t, "SUCCESS", call("parseTaskResult", ctx, body)["status"])
	// Kie music embeds its own response inside the unified job's resultJson.
	data["resultJson"] = `{"code":200,"task_id":"task_remote","data":[{"audio_url":"https://cdn.example/a.mp3","stream_audio_url":"https://cdn.example/stream-a"},{"audio_url":"https://cdn.example/b.mp3","image_url":"https://cdn.example/cover.jpg"}]}`
	result := call("parseTaskResult", ctx, body)
	require.Equal(t, "SUCCESS", result["status"])

	ctx["status"] = "SUCCESS"
	ctx["data"] = body
	list, err := plugin.Engine.Call(t.Context(), "listArtifacts", ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	ctx["artifactKey"] = alibabaObject(t, list.([]any)[1])["key"]
	ctx["clientRequest"] = map[string]any{"method": "GET"}
	assert.Equal(t, map[string]any{"url": "https://cdn.example/b.mp3", "method": "GET", "credentialless": true}, call("buildContentRequest", ctx))
	view, err := plugin.Engine.CallMember(t.Context(), "native", "task", map[string]any{}, ctx)
	require.NoError(t, err)
	assert.Nil(t, alibabaObject(t, alibabaObject(t, view)["data"])["data"])
	data["taskId"] = "other"
	assert.Equal(t, "UNKNOWN", call("parseTaskResult", ctx, body)["status"])
	data["taskId"] = "../bad"
	_, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": body})
	require.Error(t, err)

	lyrics := map[string]any{"model": "suno_lyrics", "prompt": strings.Repeat("歌", 200)}
	intent, err := plugin.Engine.CallMember(t.Context(), "native", "lyrics", map[string]any{"body": map[string]any{"kind": "json", "value": lyrics}})
	require.NoError(t, err)
	assert.Equal(t, "suno_lyrics", alibabaObject(t, intent)["model"])
	_, err = decode(lyrics)
	require.Error(t, err)
	ctx["requestBody"], ctx["model"], ctx["action"] = lyrics, "suno_lyrics", "lyrics"
	req := call("buildSubmitRequest", ctx)
	assert.Equal(t, map[string]any{"model": "ai-music-api/generate-lyrics", "input": map[string]any{"prompt": lyrics["prompt"]}}, req["body"])
	usage := call("extractUsage", ctx)
	require.Len(t, usage, 1)
	assert.EqualValues(t, 1, usage["requests"])
	for _, prompt := range []any{nil, " ", strings.Repeat("歌", 201), false} {
		lyrics["prompt"] = prompt
		_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.Error(t, err)
	}
	data["taskId"] = "task_remote"
	data["resultJson"] = `{"resultObject":{"lyricsData":[{"text":"一","title":"歌","status":"complete","private":"never"},{"text":"二","tags":"pop"},{"text":"三","status":"failed"}]}}`
	for range 2 {
		assert.Equal(t, "SUCCESS", call("parseTaskResult", ctx, body)["status"])
	}
	view, err = plugin.Engine.CallMember(t.Context(), "native", "task", map[string]any{}, ctx)
	require.NoError(t, err)
	options := alibabaObject(t, alibabaObject(t, view)["data"])["data"].([]any)
	require.Len(t, options, 2)
	assert.Equal(t, map[string]any{"title": "歌", "text": "一", "tags": ""}, options[0])
	list, err = plugin.Engine.Call(t.Context(), "listArtifacts", ctx)
	require.NoError(t, err)
	require.Empty(t, list)
	data["resultJson"] = "{}"
	assert.Equal(t, "FAILURE", call("parseTaskResult", ctx, body)["status"])
}
