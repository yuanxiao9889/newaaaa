package controller

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type streamTool struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Function struct {
		Name string `json:"name"`
	} `json:"function"`
	Tools []streamTool `json:"tools"`
}

func hasMediaTool(tools []streamTool) bool {
	for _, tool := range tools {
		for _, field := range []string{tool.Type, tool.Name, tool.Function.Name} {
			lower := strings.ToLower(field)
			if lower != "view_image" && (strings.Contains(lower, "image") || strings.Contains(lower, "video")) {
				return true
			}
		}
		if hasMediaTool(tool.Tools) {
			return true
		}
	}
	return false
}

// Only opt known text endpoints and models in. Compatible clients can request
// image or video generation through a chat endpoint, even with stream=true.
func configureTextStream(c *gin.Context, info *relaycommon.RelayInfo, policy model.TextStreamPolicy) bool {
	if !info.IsStream || info.TaskRelayInfo != nil || c.Request.Method != http.MethodPost ||
		c.GetBool("async_image_worker") || c.GetString("transfer_execution_id") != "" {
		return false
	}
	switch c.Request.URL.Path {
	case "/v1/responses":
		if info.RelayFormat != types.RelayFormatOpenAIResponses {
			return false
		}
	case "/v1/chat/completions":
		if info.RelayFormat != types.RelayFormatOpenAI {
			return false
		}
	case "/v1/messages":
		if info.RelayFormat != types.RelayFormatClaude {
			return false
		}
	default:
		return false
	}
	if service.IsMediaTaskRequest(c) || c.Query("image_task") != "" || c.Query("video_task") != "" || c.Query("async") != "" {
		return false
	}

	name := strings.ToLower(strings.TrimSpace(info.OriginModelName))
	if common.IsImageGenerationModel(name) || strings.Contains(name, "image") || strings.Contains(name, "imagine") ||
		strings.Contains(name, "video") || strings.Contains(name, "audio") {
		return false
	}
	switch {
	case strings.HasPrefix(name, "gpt-"), strings.HasPrefix(name, "chatgpt-"), strings.HasPrefix(name, "claude-"),
		strings.HasPrefix(name, "grok-"), strings.HasPrefix(name, "deepseek-"), strings.HasPrefix(name, "kimi-"),
		strings.HasPrefix(name, "qwen"), strings.HasPrefix(name, "o1-"), strings.HasPrefix(name, "o3-"), strings.HasPrefix(name, "o4-"):
	default:
		return false
	}

	// Inspect the original payload: protocol DTOs may omit passthrough fields.
	// Do not decode messages, base64 input or tool schemas a second time.
	var intent struct {
		Stream             bool            `json:"stream"`
		Model              string          `json:"model"`
		Modalities         []string        `json:"modalities"`
		OutputModalities   []string        `json:"output_modalities"`
		ResponseModalities []string        `json:"response_modalities"`
		ImageGeneration    json.RawMessage `json:"image_generation"`
		VideoGeneration    json.RawMessage `json:"video_generation"`
		ImageTask          bool            `json:"image_task"`
		VideoTask          bool            `json:"video_task"`
		Async              bool            `json:"async"`
		ImageConfig        json.RawMessage `json:"imageConfig"`
		ImageOptions       json.RawMessage `json:"image_config"`
		VideoConfig        json.RawMessage `json:"videoConfig"`
		VideoOptions       json.RawMessage `json:"video_config"`
		ExtraBody          json.RawMessage `json:"extra_body"`
		GenerationConfig   json.RawMessage `json:"generationConfig"`
		GenerationOptions  json.RawMessage `json:"generation_config"`
		Background         bool            `json:"background"`
		ToolChoice         json.RawMessage `json:"tool_choice"`
		Size               string          `json:"size"`
		Tools              []streamTool    `json:"tools"`
		Functions          []streamTool    `json:"functions"`
	}
	if common.UnmarshalBodyReusable(c, &intent) != nil || !intent.Stream || !strings.EqualFold(intent.Model, name) ||
		intent.Size != "" || intent.ImageConfig != nil || intent.ImageOptions != nil || intent.VideoConfig != nil ||
		intent.VideoOptions != nil || intent.GenerationConfig != nil || intent.GenerationOptions != nil ||
		intent.ImageGeneration != nil || intent.VideoGeneration != nil || intent.ImageTask || intent.VideoTask ||
		intent.ExtraBody != nil || intent.Background || intent.Async || hasMediaTool(intent.Tools) || hasMediaTool(intent.Functions) {
		return false
	}
	choice := strings.ToLower(string(intent.ToolChoice))
	if strings.Contains(choice, "image") || strings.Contains(choice, "video") {
		return false
	}
	for _, modalities := range [][]string{intent.Modalities, intent.OutputModalities, intent.ResponseModalities} {
		for _, modality := range modalities {
			if !strings.EqualFold(modality, "text") {
				return false
			}
		}
	}
	if policy.PingEnabled {
		info.TextStreamPingInterval = time.Duration(policy.PingSeconds) * time.Second
		info.TextStreamIdleInterval = time.Duration(policy.IdleSeconds) * time.Second
	} else {
		info.DisablePing = true
	}
	return true
}

func relayRetryCycle(c *gin.Context, textPolicy *model.RequestPolicySnapshot, start time.Time) *service.ChannelRetryCycle {
	media := service.MediaRetry(c)
	if textPolicy == nil || media != nil {
		budget := service.MediaRetryBudget(media, start)
		return &service.ChannelRetryCycle{Enabled: media != nil || model.CurrentRequestPolicy().RetryCycleEnabled, Budget: budget}
	}

	// Only limit the start of new attempts. Never put a deadline on a running
	// stream or increase a stricter time/count limit chosen by the operator.
	seconds, limit := textPolicy.TextStream.RetrySeconds, textPolicy.TextStream.MaxRetries
	if textPolicy.RetryTimeBudgetEnabled {
		seconds = min(seconds, textPolicy.RetryTimeBudgetSeconds)
		limit = min(limit, textPolicy.RetryTimeBudgetMaxRetries)
	} else {
		limit = min(limit, textPolicy.RetryTimes)
	}
	budget := service.RetryBudget{Deadline: start.Add(time.Duration(seconds) * time.Second), MaxRetries: limit}
	return &service.ChannelRetryCycle{Enabled: true, SingleRound: true, Budget: budget}
}
