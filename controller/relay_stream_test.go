package controller

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelayKeepAliveDuringImagePreparation(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	previousCount, previousMedia := constant.CountToken, constant.GetMediaToken
	fetchSettings := system_setting.GetFetchSetting()
	previousFetchSettings := *fetchSettings
	fetchSettings.AllowPrivateIp = true
	fetchSettings.AllowedPorts = []string{"1-65535"}
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 1
	constant.CountToken, constant.GetMediaToken = true, true
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
		constant.CountToken, constant.GetMediaToken = previousCount, previousMedia
		*fetchSettings = previousFetchSettings
	})
	service.InitHttpClient()

	imageRequested := make(chan struct{})
	releaseImage := make(chan struct{})
	var releaseOnce sync.Once
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(imageRequested)
		<-releaseImage
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer imageServer.Close()
	engine := gin.New()
	engine.POST("/v1/messages", func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "claude-sonnet-4-20250514")
		Relay(c, types.RelayFormatClaude)
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	defer releaseOnce.Do(func() { close(releaseImage) })

	body := `{"model":"claude-sonnet-4-20250514","max_tokens":16,"stream":true,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"` + imageServer.URL + `"}}]}]}`
	client := &http.Client{Timeout: 4 * time.Second}
	response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader(body))
	require.NoError(t, err, "the gateway must send keepalive while its image download is blocked")
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))
	reader := bufio.NewReader(response.Body)
	for range 2 {
		line, readErr := reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, ": PING\n", line)
		line, readErr = reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, "\n", line)
	}
	select {
	case <-imageRequested:
	default:
		t.Fatal("the request never reached image preparation")
	}
	releaseOnce.Do(func() { close(releaseImage) })
	remaining, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(remaining), "event: error\n")
	require.Contains(t, string(remaining), `"type":"error"`)
	require.Contains(t, string(remaining), "data: ")
}

func TestRelayKeepAliveAcrossUpstreamRetries(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 1
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
	})
	service.InitHttpClient()
	var attempts atomic.Int32
	retryStarted, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		close(retryStarted)
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: ok\n\n")
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	engine := gin.New()
	engine.POST("/v1/messages", func(c *gin.Context) {
		stop := helper.StartStreamKeepAlive(c, 10*time.Millisecond)
		defer stop()
		if !assert.NoError(t, http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(5*time.Second))) {
			return
		}
		info := &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}}
		for range 2 {
			request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, upstream.URL, strings.NewReader("{}"))
			if !assert.NoError(t, err) {
				return
			}
			response, err := channel.DoRequest(c, request, info)
			if !assert.NoError(t, err) {
				return
			}
			if response.StatusCode == http.StatusTooManyRequests {
				response.Body.Close()
				continue
			}
			_, _ = io.Copy(c.Writer, response.Body)
			response.Body.Close()
		}
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	defer releaseOnce.Do(func() { close(release) })
	client := &http.Client{Timeout: 4 * time.Second}
	response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader("{}"))
	require.NoError(t, err)
	defer response.Body.Close()
	select {
	case <-retryStarted:
	case <-time.After(time.Second):
		t.Fatal("the upstream retry did not start")
	}
	reader := bufio.NewReader(response.Body)
	for range 2 {
		line, readErr := reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, ": PING\n", line)
		line, readErr = reader.ReadString('\n')
		require.NoError(t, readErr)
		require.Equal(t, "\n", line)
	}
	releaseOnce.Do(func() { close(release) })
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(body), "data: ok\n\n")
	require.Equal(t, int32(2), attempts.Load())
}

func TestRelayKeepAlivePreservesValidationErrors(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled := settings.PingIntervalEnabled
	settings.PingIntervalEnabled = true
	t.Cleanup(func() { settings.PingIntervalEnabled = previousEnabled })
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"claude-sonnet-4-20250514","stream":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	Relay(c, types.RelayFormatClaude)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
	require.NotContains(t, recorder.Body.String(), ": PING")
}

func TestStreamKeepAlivePreservesFastHTTPFailures(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled, previousInterval := settings.PingIntervalEnabled, settings.PingIntervalSeconds
	settings.PingIntervalEnabled, settings.PingIntervalSeconds = true, 60
	t.Cleanup(func() {
		settings.PingIntervalEnabled, settings.PingIntervalSeconds = previousEnabled, previousInterval
	})
	service.InitHttpClient()
	for _, status := range []int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"error":"request rejected"}`)
			}))
			defer upstream.Close()
			engine := gin.New()
			engine.POST("/v1/messages", func(c *gin.Context) {
				stop := helper.StartStreamKeepAlive(c, time.Minute)
				defer stop()
				request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, upstream.URL, strings.NewReader("{}"))
				if !assert.NoError(t, err) {
					return
				}
				info := &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}}
				response, err := channel.DoRequest(c, request, info)
				if !assert.NoError(t, err) {
					return
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				if assert.NoError(t, err) {
					c.Header("Content-Type", "application/json")
					c.Data(response.StatusCode, "application/json", body)
				}
			})
			gateway := httptest.NewServer(engine)
			defer gateway.Close()
			client := &http.Client{Timeout: 4 * time.Second}
			response, err := client.Post(gateway.URL+"/v1/messages", "application/json", strings.NewReader("{}"))
			require.NoError(t, err)
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, status, response.StatusCode)
			require.Equal(t, "application/json", response.Header.Get("Content-Type"))
			require.JSONEq(t, `{"error":"request rejected"}`, string(body))
		})
	}
}

func TestRelayKeepAliveHonorsStreamSettings(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousEnabled := settings.PingIntervalEnabled
	previousCount, previousMedia, previousNonStreamMedia := constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream
	constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = true, true, true
	t.Cleanup(func() {
		settings.PingIntervalEnabled = previousEnabled
		constant.CountToken, constant.GetMediaToken, constant.GetMediaTokenNotStream = previousCount, previousMedia, previousNonStreamMedia
	})
	for _, test := range []struct {
		name    string
		enabled bool
		stream  bool
	}{
		{name: "ping disabled", enabled: false, stream: true},
		{name: "non-streaming", enabled: true, stream: false},
		{name: "fast streaming failure", enabled: true, stream: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings.PingIntervalEnabled = test.enabled
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			body := `{"model":"claude-sonnet-4-20250514","max_tokens":16,"stream":` + strconv.FormatBool(test.stream) + `,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"!"}}]}]}`
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "claude-sonnet-4-20250514")
			Relay(c, types.RelayFormatClaude)
			require.Equal(t, http.StatusBadGateway, recorder.Code)
			require.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
			require.NotContains(t, recorder.Body.String(), ": PING")
			var response map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			require.Equal(t, "error", response["type"])
		})
	}
}

func TestRelayStreamErrorAfterKeepAlive(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatClaude, types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses} {
		t.Run(string(format), func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/stream", nil)
			helper.SetEventStreamHeaders(c)
			require.NoError(t, helper.PingData(c))
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://provider.example")
			common.SetContextKey(c, constant.ContextKeyUpstreamRequestOrigin, "https://provider.example")
			apiError := types.NewErrorWithStatusCode(errors.New("upstream rejected input at https://provider.example/v1/messages"), types.ErrorCodeBadResponseStatusCode, http.StatusBadRequest)
			writeRelayStreamError(c, format, apiError, true)
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
			require.Contains(t, recorder.Body.String(), "upstream rejected input")
			require.NotContains(t, recorder.Body.String(), "provider.example")
			status, ok := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
			require.True(t, ok)
			require.True(t, status.ResponseFailed(), "stream errors must not consume the successful-request rate limit")
			require.Equal(t, http.StatusBadRequest, status.OutcomeSnapshot().ErrorStatus)
			if format == types.RelayFormatClaude {
				require.Contains(t, recorder.Body.String(), "event: error\n")
			} else if format == types.RelayFormatOpenAIResponses {
				require.Contains(t, recorder.Body.String(), "event: error\n")
				require.Contains(t, recorder.Body.String(), `"type":"error"`)
				require.Contains(t, recorder.Body.String(), `"sequence_number":0`)
				require.NotContains(t, recorder.Body.String(), "[DONE]")
			} else {
				require.Contains(t, recorder.Body.String(), "data: [DONE]")
			}
		})
	}
}

func TestTextStreamScope(t *testing.T) {
	t.Setenv("TEXT_STREAM_PING_SECONDS", "")
	settings := operation_setting.GetGeneralSetting()
	enabled := settings.PingIntervalEnabled
	settings.PingIntervalEnabled = false
	t.Cleanup(func() { settings.PingIntervalEnabled = enabled })
	for _, tc := range []struct {
		name, path, model, extra string
		format                   types.RelayFormat
		want                     bool
	}{
		{"Codex", "/v1/responses", "gpt-6.3-astra", `,"tools":[{"type":"function","name":"view_image"}]`, types.RelayFormatOpenAIResponses, true},
		{"chat", "/v1/chat/completions", "grok-4.7", `,"modalities":["text"]`, types.RelayFormatOpenAI, true},
		{"messages", "/v1/messages", "claude-sonnet-4", "", types.RelayFormatClaude, true},
		{"non streaming", "/v1/responses", "gpt-6.3-astra", "", types.RelayFormatOpenAIResponses, false},
		{"image tool", "/v1/responses", "gpt-6.3-astra", `,"tools":[{"type":"image_generation"}]`, types.RelayFormatOpenAIResponses, false},
		{"nested tool", "/v1/responses", "gpt-6.3-astra", `,"tools":[{"type":"namespace","tools":[{"name":"generate_image"}]}]`, types.RelayFormatOpenAIResponses, false},
		{"legacy function", "/v1/chat/completions", "gpt-4o", `,"functions":[{"name":"generate_video"}]`, types.RelayFormatOpenAI, false},
		{"image options", "/v1/responses", "gpt-4o", `,"image_generation":{}`, types.RelayFormatOpenAIResponses, false},
		{"video output", "/v1/chat/completions", "gpt-4o", `,"output_modalities":["video"]`, types.RelayFormatOpenAI, false},
		{"image output", "/v1/chat/completions", "gpt-4o", `,"response_modalities":["IMAGE"]`, types.RelayFormatOpenAI, false},
		{"async body", "/v1/responses", "gpt-4o", `,"async":true,"image_task":true`, types.RelayFormatOpenAIResponses, false},
		{"video tool", "/v1/chat/completions", "gpt-4o", `,"tools":[{"type":"function","function":{"name":"generate_video"}}]`, types.RelayFormatOpenAI, false},
		{"image choice", "/v1/responses", "gpt-4o", `,"tool_choice":{"type":"image_generation"}`, types.RelayFormatOpenAIResponses, false},
		{"image modality", "/v1/chat/completions", "gpt-4o", `,"modalities":["text","IMAGE"]`, types.RelayFormatOpenAI, false},
		{"image model", "/v1/responses", "gpt-image-2", "", types.RelayFormatOpenAIResponses, false},
		{"video model", "/v1/chat/completions", "grok-imagine-video", "", types.RelayFormatOpenAI, false},
		{"async", "/v1/responses?async=true&image_task=true", "gpt-4o", "", types.RelayFormatOpenAIResponses, false},
		{"native image", "/v1/images/generations", "gpt-4o", "", types.RelayFormatOpenAIImage, false},
		{"native video", "/v1/videos", "gpt-4o", "", types.RelayFormatTask, false},
		{"gemini", "/v1beta/models/abc:streamGenerateContent", "gemini-4-neon", "", types.RelayFormatGemini, false},
		{"unknown", "/v1/chat/completions", "custom", "", types.RelayFormatOpenAI, false},
		{"passthrough", "/v1/messages", "claude-sonnet-4", `,"extra_body":{"video":true}`, types.RelayFormatClaude, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := tc.name != "non streaming"
			body := `{"model":"` + tc.model + `","stream":` + strconv.FormatBool(stream) + tc.extra + "}"
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			defer common.CleanupBodyStorage(c)
			info := &relaycommon.RelayInfo{IsStream: stream, OriginModelName: tc.model, RelayFormat: tc.format}
			policy := model.CurrentRequestPolicy()
			require.Equal(t, tc.want, configureTextStream(c, info, policy.TextStream))
			if !tc.want {
				policy = nil
			}
			require.Equal(t, tc.want, relayRetryCycle(c, policy, time.Now()).SingleRound)
			if tc.want {
				assert.Equal(t, 5*time.Second, helper.StreamPingInterval(info))
				assert.Equal(t, 15*time.Second, info.TextStreamIdleInterval)
				info.DisablePing = true
			}
			assert.Zero(t, helper.StreamPingInterval(info))
			data, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			assert.Equal(t, body, string(data))
		})
	}
}

func TestTextStreamRetryLimits(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	previous := model.CurrentRequestPolicy().Options
	t.Cleanup(func() { require.NoError(t, model.UpdateRequestPolicyOptions(previous)) })
	require.NoError(t, model.UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "3", "RetryCycleEnabled": "true", "RetryTimeBudgetEnabled": "true", "RetryTimeBudgetSeconds": "60", "RetryTimeBudgetMaxRetries": "15"}))
	start := time.Now()
	c := newPinRetryContext()
	cycle := relayRetryCycle(c, model.CurrentRequestPolicy(), start)
	assert.Equal(t, 2, cycle.Budget.Remaining(99, 1, start))
	assert.Equal(t, 1, cycle.Budget.Remaining(99, 2, start))
	assert.Zero(t, cycle.Budget.Remaining(99, 3, start))
	assert.Zero(t, cycle.Budget.Remaining(99, 1, start.Add(12*time.Second)))
	assert.NoError(t, c.Request.Context().Err())
	legacy := relayRetryCycle(c, nil, start)
	assert.Equal(t, 15, legacy.Budget.Remaining(99, 1, start.Add(13*time.Second)))
	assert.False(t, legacy.SingleRound)

	const name = "gpt-6.3-astra"
	for _, id := range []int{401, 402} {
		ch := model.Channel{Id: id, Name: "fixture", Type: constant.ChannelTypeOpenAI, Key: "fixture", Group: "default", Models: name, Status: common.ChannelStatusEnabled, Priority: common.GetPointer(int64(1))}
		require.NoError(t, db.Create(&ch).Error)
		require.NoError(t, ch.AddAbilities(db))
	}
	param := &service.RetryParam{Ctx: c, ModelName: name, TokenGroup: "default", Cycle: cycle, Retry: common.GetPointer(1)}
	cycle.History = []string{"401"}
	ch, _, err := service.CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, ch)
	assert.Equal(t, 402, ch.Id)
	cycle.History = append(cycle.History, "402")
	last := types.NewOpenAIError(errors.New("busy"), types.ErrorCodeBadResponseStatusCode, http.StatusServiceUnavailable)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}, LastError: last, OriginModelName: name}
	ch, apiErr := getChannel(c, info, param)
	assert.Nil(t, ch)
	assert.Same(t, last, apiErr)
	require.NoError(t, model.UpdateRequestPolicyOptions(map[string]string{"RetryTimeBudgetMaxRetries": "1", "RetryTimeBudgetSeconds": "3"}))
	strict := relayRetryCycle(c, model.CurrentRequestPolicy(), start)
	assert.Zero(t, strict.Budget.Remaining(99, 2, start))
	assert.Zero(t, strict.Budget.Remaining(99, 1, start.Add(3*time.Second)))
	require.NoError(t, model.UpdateRequestPolicyOptions(map[string]string{"RetryTimeBudgetEnabled": "false", "RetryTimes": "0"}))
	assert.Zero(t, relayRetryCycle(c, model.CurrentRequestPolicy(), start).Budget.Remaining(0, 1, start))
}

func TestTextStreamPolicyAPI(t *testing.T) {
	modelManagementDB(t, "sqlite", "")
	previous := model.CurrentRequestPolicy().Options
	t.Cleanup(func() { require.NoError(t, model.UpdateRequestPolicyOptions(previous)) })
	router := gin.New()
	router.PATCH("/policy", UpdateRequestPolicy)
	change := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/policy", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w
	}
	w := change(`{"options":{"TextStreamPingEnabled":"true","TextStreamPingSeconds":"7","TextStreamIdleSeconds":"17","TextStreamRetrySeconds":"9","TextStreamMaxRetries":"1","RetryTimeBudgetEnabled":"true","RetryTimeBudgetMaxRetries":"15","RetryTimeBudgetSeconds":"60"}}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"text_stream_stats"`)
	assert.Contains(t, w.Body.String(), `"avg_first_data_ms"`)
	assert.Contains(t, w.Body.String(), `"TextStreamIdleSeconds":"17"`)
	w = change(`{"options":{"TextStreamPingEnabled":"false","TextStreamIdleSeconds":"0"}}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid text stream settings")
	c := newPinRetryContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-6.3-astra","input":"hello","stream":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	defer common.CleanupBodyStorage(c)
	info := &relaycommon.RelayInfo{IsStream: true, OriginModelName: "gpt-6.3-astra", RelayFormat: types.RelayFormatOpenAIResponses}
	policy := model.CurrentRequestPolicy()
	require.True(t, configureTextStream(c, info, policy.TextStream))
	assert.Equal(t, 7*time.Second, helper.StreamPingInterval(info))
	assert.Equal(t, 17*time.Second, info.TextStreamIdleInterval)
	start := time.Now()
	budget := relayRetryCycle(c, policy, start).Budget
	assert.Equal(t, 1, budget.Remaining(15, 1, start))
	assert.Zero(t, budget.Remaining(15, 1, start.Add(9*time.Second)))
	require.Equal(t, http.StatusOK, change(`{"options":{"TextStreamPingEnabled":"false","TextStreamMaxRetries":"0"}}`).Code)
	off := &relaycommon.RelayInfo{IsStream: true, OriginModelName: info.OriginModelName, RelayFormat: info.RelayFormat}
	require.True(t, configureTextStream(c, off, model.CurrentRequestPolicy().TextStream))
	assert.Zero(t, helper.StreamPingInterval(off))
	assert.Zero(t, relayRetryCycle(c, model.CurrentRequestPolicy(), start).Budget.Remaining(15, 1, start))
	assert.Equal(t, 1, relayRetryCycle(c, policy, start).Budget.Remaining(15, 1, start))
	assert.Equal(t, 7*time.Second, helper.StreamPingInterval(info), "in-flight stream keeps its interval")
}

func TestTextStreamReplaySafety(t *testing.T) {
	c := newPinRetryContext()
	helper.SetEventStreamHeaders(c)
	require.NoError(t, helper.PingData(c))
	rejection := func(code int) *types.NewAPIError {
		return service.RelayErrorHandler(c.Request.Context(), &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"busy"}}`))}, false)
	}
	info := &relaycommon.RelayInfo{}
	busy := rejection(503)
	require.True(t, service.CanRetryTextStream(c, info, busy), "only a ping and an explicit rejection")
	assert.False(t, service.CanRetryTextStream(c, info, rejection(408)))
	assert.False(t, service.CanRetryTextStream(c, info, rejection(499)))
	assert.False(t, service.CanRetryTextStream(c, info, rejection(504)))
	assert.False(t, service.CanRetryTextStream(c, info, rejection(524)))
	assert.False(t, service.CanRetryTextStream(c, info, types.NewError(io.ErrUnexpectedEOF, types.ErrorCodeDoRequestFailed)))
	assert.False(t, service.CanRetryTextStream(c, &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}, busy))
	assert.False(t, service.CanRetryTextStream(c, &relaycommon.RelayInfo{ReceivedResponseCount: 1}, busy))
	assert.False(t, service.CanRetryTextStream(c, &relaycommon.RelayInfo{SendResponseCount: 1}, busy))
	ctx, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	cancel()
	assert.False(t, service.CanRetryTextStream(c, info, busy))
}

func TestTextStreamWindow(t *testing.T) {
	var w textStreamWindow
	now := time.Unix(36000, 0)
	w.record(now.Add(-time.Hour), true, false, false, time.Second)
	w.record(now.Add(-59*time.Minute), false, true, false, -1)
	w.record(now, false, true, false, time.Second)
	w.record(now, false, false, true, -1)
	w.record(now, true, true, true, 2*time.Second)
	s := w.summary(now)
	assert.Equal(t, textStreamCounters{Total: 4, Completed: 1, CanceledBeforeData: 1, DisconnectedAfterData: 1, Failed: 1, Retried: 2, Recovered: 1, FirstDataSamples: 2, firstDataTotalMS: 3000}, s.textStreamCounters)
	assert.EqualValues(t, 1500, s.AvgFirstDataMS)
	assert.EqualValues(t, 3, w.summary(now.Add(time.Minute)).Total)
	assert.Empty(t, w.summary(now.Add(time.Hour)))
}

func TestTextStreamResultExcludesFailedHTTP200(t *testing.T) {
	for _, tc := range []struct {
		reason string
		failed bool
	}{
		{"max_output_tokens", false}, {"max_tokens", false},
		{"content_filter", true}, {"unknown", true}, {"", true},
	} {
		t.Run("terminal-"+tc.reason, func(t *testing.T) {
			c := newPinRetryContext()
			info := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
			info.StreamStatus.RequireTerminal()
			if tc.reason != "" {
				info.StreamStatus.MarkIncomplete(tc.reason)
			}
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
			recordTextStreamResult(c, info, nil)
			assert.Equal(t, tc.failed, common.GetContextKeyBool(c, constant.ContextKeyTextStreamFailed))
		})
	}
	for _, reason := range []relaycommon.StreamEndReason{relaycommon.StreamEndReasonDone, relaycommon.StreamEndReasonTimeout, relaycommon.StreamEndReasonClientGone, relaycommon.StreamEndReasonPingFail} {
		t.Run(string(reason), func(t *testing.T) {
			c := newPinRetryContext()
			helper.SetEventStreamHeaders(c)
			require.NoError(t, helper.PingData(c))
			info := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
			info.StreamStatus.SetEndReason(reason, nil)
			service.MarkRequestPolicySuccess(c, info.StreamStatus)
			recordTextStreamResult(c, info, nil)
			assert.Equal(t, http.StatusOK, c.Writer.Status())
			assert.Equal(t, reason != relaycommon.StreamEndReasonDone, common.GetContextKeyBool(c, constant.ContextKeyTextStreamFailed))
		})
	}
}

func TestTextStreamRetryKeepsPingSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
		info := &relaycommon.RelayInfo{
			IsStream: true, RelayFormat: types.RelayFormatOpenAI,
			TextStreamPingInterval: 5 * time.Second, TextStreamIdleInterval: 15 * time.Second,
		}

		// The first attempt fails before the initial heartbeat. The next
		// attempt inherits the original five-second deadline.
		stop := helper.StartUpstreamKeepAlive(c, info)
		<-time.After(3 * time.Second)
		stop()
		assert.Empty(t, recorder.Body.String())
		stop = helper.StartUpstreamKeepAlive(c, info)
		<-time.After(2 * time.Second)
		synctest.Wait()
		assert.Equal(t, ": PING\n\n", recorder.Body.String())
		<-time.After(2 * time.Second)
		stop()

		// A retry after the first heartbeat must respect the remaining idle
		// interval. Cancellation stops future heartbeats, even on a slow call.
		stop = helper.StartUpstreamKeepAlive(c, info)
		defer stop()
		<-time.After(12 * time.Second)
		synctest.Wait()
		assert.Equal(t, ": PING\n\n", recorder.Body.String())
		<-time.After(time.Second)
		synctest.Wait()
		assert.Equal(t, ": PING\n\n: PING\n\n", recorder.Body.String())
		cancel()
		<-time.After(15 * time.Second)
		synctest.Wait()
		assert.Equal(t, ": PING\n\n: PING\n\n", recorder.Body.String())
	})
}

func TestTextStreamPingBeforeAndAfterHeaders(t *testing.T) {
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	settings := operation_setting.GetGeneralSetting()
	previous := settings.PingIntervalEnabled
	settings.PingIntervalEnabled = false
	t.Cleanup(func() { settings.PingIntervalEnabled = previous })
	service.InitHttpClient()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	responsesReady := make(chan struct{}, 2)
	headers, data := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/responses" {
			select {
			case responsesReady <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-headers:
		}
		if r.URL.Query().Has("reject") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		w.Header().Set("X-Codex-Turn-State", "turn-state")
		w.Header().Set("X-Reasoning-Included", "true")
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		select {
		case <-ctx.Done():
			return
		case <-data:
		}
		_, _ = io.WriteString(w, "data: ok\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()

	engine := gin.New()
	engine.POST("/v1/*endpoint", func(c *gin.Context) {
		info := &relaycommon.RelayInfo{
			IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}, RelayFormat: types.RelayFormatOpenAI,
			TextStreamPingInterval: 10 * time.Millisecond, TextStreamIdleInterval: 30 * time.Millisecond,
		}
		if c.Request.URL.Path == "/v1/responses" {
			info.RelayFormat = types.RelayFormatOpenAIResponses
		}
		req, err := http.NewRequest(http.MethodPost, upstream.URL+c.Request.URL.RequestURI(), strings.NewReader("{}"))
		if !assert.NoError(t, err) {
			return
		}
		resp, err := channel.DoRequest(c, req, info)
		if !assert.NoError(t, err) {
			return
		}
		if resp.StatusCode != http.StatusOK {
			defer resp.Body.Close()
			c.Header("Content-Type", resp.Header.Get("Content-Type"))
			c.Status(resp.StatusCode)
			_, _ = io.Copy(c.Writer, resp.Body)
			return
		}
		helper.StreamScannerHandler(c, resp, info, func(chunk string, _ *helper.StreamResult) {
			assert.NoError(t, helper.StringData(c, chunk))
		})
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	client := gateway.Client()
	post := func(path string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway.URL+path, strings.NewReader("{}"))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return client.Do(req)
	}

	// Wait until both Responses requests are blocked upstream. Use actual Chat
	// keepalives as the release signal, without assuming a scheduling delay.
	type result struct {
		response *http.Response
		err      error
	}
	replies := make(chan result, 2)
	var clients sync.WaitGroup
	defer clients.Wait()
	defer cancel()
	for _, path := range []string{"/v1/responses", "/v1/responses?reject=true"} {
		clients.Go(func() {
			resp, err := post(path)
			replies <- result{resp, err}
		})
	}
	for range 2 {
		select {
		case <-responsesReady:
		case <-ctx.Done():
			t.Fatal("Responses requests never reached the upstream")
		}
	}
	chat, err := post("/v1/chat/completions")
	require.NoError(t, err)
	defer chat.Body.Close()
	require.Equal(t, http.StatusOK, chat.StatusCode)
	require.Equal(t, "text/event-stream", chat.Header.Get("Content-Type"))
	chatReader := bufio.NewReader(chat.Body)
	for range 2 {
		line, err := chatReader.ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, ": PING\n", line)
		line, err = chatReader.ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, "\n", line)
	}
	close(headers)

	var codexReader *bufio.Reader
	for range 2 {
		reply := <-replies
		require.NoError(t, reply.err)
		resp := reply.response
		defer resp.Body.Close()
		if resp.Request.URL.Query().Has("reject") {
			require.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
			require.Equal(t, "application/json", resp.Header.Get("Content-Type"))
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.JSONEq(t, `{"error":"busy"}`, string(body))
			continue
		}
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
		require.Equal(t, "turn-state", resp.Header.Get("X-Codex-Turn-State"))
		require.Equal(t, "true", resp.Header.Get("X-Reasoning-Included"))
		codexReader = bufio.NewReader(resp.Body)
		line, err := codexReader.ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, ": PING\n", line)
	}
	require.NotNil(t, codexReader)
	close(data)
	for _, reader := range []*bufio.Reader{chatReader, codexReader} {
		remaining, err := io.ReadAll(reader)
		require.NoError(t, err)
		assert.True(t, strings.HasSuffix(string(remaining), "data: ok\n\n"))
	}
}

func TestStreamKeepAliveCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	requestContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Request = httptest.NewRequest(http.MethodPost, "/stream", nil).WithContext(requestContext)
	stop := helper.StartStreamKeepAlive(c, time.Hour)
	cancel()
	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("keepalive did not stop after client cancellation")
	}
	_, err := c.Writer.WriteString("data: done\n\n")
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(recorder.Body.String(), "data: done\n\n"))
}
