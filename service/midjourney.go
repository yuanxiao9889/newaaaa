package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
)

func CovertMjpActionToModelName(mjAction string) string {
	modelName := "mj_" + strings.ToLower(mjAction)
	if mjAction == constant.MjActionSwapFace {
		modelName = "swap_face"
	}
	return modelName
}

// WriteMidjourneyError uses the same diagnostic as task and log views while
// retaining the original response for administrators. HTTP and MJ business
// status codes stay separate, including business failures returned with HTTP 200.
func WriteMidjourneyError(c *gin.Context, response *dto.MidjourneyResponse, status int, info *relaycommon.RelayInfo) {
	reason := response.Description
	public := common.MidjourneyPublicError(response.LocalErrorCode, reason, 0, response.LocalErrorCode != "")
	if response.LocalErrorCode != "" {
		status = public.StatusCode
	}
	errorType := "upstream_error"
	if response.LocalErrorCode != "" {
		errorType = "new_api_error"
	}
	userID, tokenID := c.GetInt("id"), c.GetInt("token_id")
	modelName, group := c.GetString("original_model"), c.GetString("group")
	if info != nil {
		userID, tokenID = info.UserId, info.TokenId
		modelName, group = info.OriginModelName, info.UsingGroup
	}
	if constant.ErrorLogEnabled && userID > 0 {
		other := model.NewLogOther()
		other.SetPublic("error_type", errorType)
		other.SetPublic("error_code", response.LocalErrorCode)
		other.SetPublic("status_code", status)
		other.SetAdmin("midjourney_error", reason)
		other.SetAdmin("midjourney_response", response)
		AppendRelayLogAdminInfo(c, info, other)
		model.RecordErrorLog(c, userID, c.GetInt("channel_id"), modelName, c.GetString("token_name"), reason, tokenID, 0, false, group, other)
	}
	c.Header("X-Error-Code", public.Code)
	if requestID := c.GetString(common.RequestIdKey); requestID != "" {
		c.Header("X-Request-Id", requestID)
	}
	c.JSON(status, gin.H{
		"code": response.Code, "error_code": public.Code, "type": errorType,
		"description": public.Summary(), "message": public.Summary(),
	})
}

// PreConsumeMidjourneyTaskBilling reserves the full fixed price before sending
// the request upstream. Legacy Midjourney tasks are billed from the wallet.
func PreConsumeMidjourneyTaskBilling(c *gin.Context, info *relaycommon.RelayInfo, quota int) (*BillingSession, *dto.MidjourneyResponse) {
	if info == nil || quota < 0 || info.BillingSource == BillingSourceSubscription {
		return nil, MidjourneyErrorWrapper(4, "invalid_midjourney_billing")
	}
	info.ForcePreConsume = true
	billing := &BillingSession{
		relayInfo: info,
		funding:   &WalletFunding{userId: info.UserId, immediate: true},
	}
	if err := billing.preConsume(c, quota); err != nil {
		publicError := common.ClassifyPublicError(string(err.GetErrorCode()), err.Error(), err.StatusCode, true)
		if publicError.Code == "insufficient_token_quota" || publicError.Code == "insufficient_user_quota" {
			return nil, &dto.MidjourneyResponse{
				Code: 4, Description: publicError.Summary(), LocalErrorCode: publicError.Code,
			}
		}
		logger.LogError(c, "Midjourney pre-consume failed: "+err.Error())
		return nil, MidjourneyErrorWrapper(4, "pre_consume_quota_failed")
	}
	return billing, nil
}

// PrepareMidjourneyTaskBilling sets the durable refund marker before the task is inserted.
func PrepareMidjourneyTaskBilling(relayInfo *relaycommon.RelayInfo, task *model.Midjourney, quota int, shouldBill bool) (bool, error) {
	if task == nil {
		return false, errors.New("Midjourney task is nil")
	}
	task.Quota = 0
	task.TokenId = 0
	task.BillingChannelId = 0
	if !shouldBill {
		return false, nil
	}
	if relayInfo == nil {
		return false, errors.New("relay info is nil")
	}
	if quota < 0 {
		return false, errors.New("quota cannot be negative")
	}
	if relayInfo.BillingSource == BillingSourceSubscription {
		return false, errors.New("legacy Midjourney billing does not support subscriptions")
	}

	task.Quota = quota
	if !relayInfo.IsPlayground {
		task.TokenId = relayInfo.TokenId
	}
	task.BillingChannelId = task.ChannelId
	if relayInfo.ChannelMeta != nil && relayInfo.ChannelId > 0 {
		task.BillingChannelId = relayInfo.ChannelId
	}
	return true, nil
}

// SettleMidjourneyTaskBilling commits the reservation after persisting the task.
func SettleMidjourneyTaskBilling(relayInfo *relaycommon.RelayInfo, task *model.Midjourney, prepared bool, billing *BillingSession) (bool, error) {
	if !prepared {
		return false, nil
	}
	if relayInfo == nil {
		return false, errors.New("relay info is nil")
	}
	if task == nil || task.Id == 0 {
		return false, errors.New("Midjourney task must be persisted before billing")
	}

	// A later auto group can be cheaper. Settle releases the unused balance.
	if billing == nil || task.Quota < 0 || billing.GetPreConsumedQuota() < task.Quota {
		return false, errors.New("Midjourney billing reservation does not match task quota")
	}
	if err := billing.Settle(task.Quota); err != nil {
		return false, err
	}
	if task.Quota > 0 {
		checkAndSendQuotaNotify(relayInfo, task.Quota, 0)
	}
	return true, nil
}

// RefundMidjourneyQuota reverses every accounting element recorded for a billed legacy task.
func RefundMidjourneyQuota(ctx context.Context, task *model.Midjourney, reason string) bool {
	quota := task.Quota
	if quota == 0 {
		return true
	}

	if err := model.IncreaseUserQuota(task.UserId, quota, false); err != nil {
		logger.LogWarn(ctx, common.LogText("failed to refund Midjourney user quota, task %s: %s", task.MjId, err.Error()))
		return false
	}

	if task.TokenId > 0 {
		tokenKey := resolveTokenKey(ctx, task.TokenId, task.MjId)
		if tokenKey != "" {
			if err := model.IncreaseTokenQuota(task.TokenId, tokenKey, quota); err != nil {
				logger.LogWarn(ctx, common.LogText("failed to refund Midjourney token quota, task %s: %s", task.MjId, err.Error()))
			}
		}
	}

	billingChannelId := task.GetBillingChannelId()
	model.UpdateUserUsedQuota(task.UserId, -quota)
	model.UpdateChannelUsedQuota(billingChannelId, -quota)
	other := model.NewLogOther()
	other.SetPublic("task_id", task.MjId)
	other.SetPublic("reason", reason)
	other.SetAdmin("midjourney_error", task.FailReason)
	model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{
		UserId:    task.UserId,
		LogType:   model.LogTypeRefund,
		ChannelId: billingChannelId,
		ModelName: CovertMjpActionToModelName(task.Action),
		Quota:     quota,
		TokenId:   task.TokenId,
		Other:     other,
	})

	task.Quota = 0
	if err := task.UpdateBillingState(); err != nil {
		logger.LogError(ctx, common.LogText("Midjourney refund succeeded but clearing the quota failed, task %s: %s", task.MjId, err.Error()))
	}
	return true
}

// MidjourneyRetryCycle uses the first dispatch as the deadline anchor, even
// when the next attempt is owned by the background poller.
func MidjourneyRetryCycle(media *model.MediaRetryState, start time.Time) ChannelRetryCycle {
	budget := MediaRetryBudget(media, start)
	return ChannelRetryCycle{
		Enabled: true, Budget: budget,
		SingleRound: media == nil && (budget.Deadline.IsZero() || !model.CurrentRequestPolicy().RetryCycleEnabled),
	}
}

func IndependentMidjourneyRequest(mode int, req *dto.MidjourneyRequest) bool {
	switch mode {
	case relayconstant.RelayModeMidjourneyImagine, relayconstant.RelayModeMidjourneyDescribe,
		relayconstant.RelayModeMidjourneyBlend, relayconstant.RelayModeMidjourneyShorten,
		relayconstant.RelayModeMidjourneyEdits, relayconstant.RelayModeMidjourneyUpload,
		relayconstant.RelayModeMidjourneyVideo:
		return req.TaskId == "" && req.CustomId == ""
	}
	return false
}

func GetMjRequestModel(relayMode int, midjRequest *dto.MidjourneyRequest) (string, *dto.MidjourneyResponse, bool) {
	action := ""
	if relayMode == relayconstant.RelayModeMidjourneyAction {
		// plus request
		err := CoverPlusActionToNormalAction(midjRequest)
		if err != nil {
			return "", err, false
		}
		action = midjRequest.Action
	} else {
		switch relayMode {
		case relayconstant.RelayModeMidjourneyImagine:
			action = constant.MjActionImagine
		case relayconstant.RelayModeMidjourneyVideo:
			action = constant.MjActionVideo
		case relayconstant.RelayModeMidjourneyEdits:
			action = constant.MjActionEdits
		case relayconstant.RelayModeMidjourneyDescribe:
			action = constant.MjActionDescribe
		case relayconstant.RelayModeMidjourneyBlend:
			action = constant.MjActionBlend
		case relayconstant.RelayModeMidjourneyShorten:
			action = constant.MjActionShorten
		case relayconstant.RelayModeMidjourneyChange:
			action = midjRequest.Action
		case relayconstant.RelayModeMidjourneyModal:
			action = constant.MjActionModal
		case relayconstant.RelayModeSwapFace:
			action = constant.MjActionSwapFace
		case relayconstant.RelayModeMidjourneyUpload:
			action = constant.MjActionUpload
		case relayconstant.RelayModeMidjourneySimpleChange:
			params := ConvertSimpleChangeParams(midjRequest.Content)
			if params == nil {
				return "", MidjourneyErrorWrapper(constant.MjRequestError, "invalid_request"), false
			}
			action = params.Action
		case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition, relayconstant.RelayModeMidjourneyNotify:
			return "", nil, true
		default:
			return "", MidjourneyErrorWrapper(constant.MjRequestError, "unknown_relay_action"), false
		}
	}
	modelName := CovertMjpActionToModelName(action)
	speedMode := strings.ToLower(strings.TrimSpace(midjRequest.SpeedMode))
	switch speedMode {
	case "":
		// Keep the canonical model name for clients that predate speed routing.
	case constant.MjSpeedModeFast, constant.MjSpeedModeRelax:
		if strings.HasPrefix(modelName, "mj_") {
			modelName = "mj_" + speedMode + "_" + strings.TrimPrefix(modelName, "mj_")
		}
	default:
		return "", MidjourneyErrorWrapper(constant.MjRequestError, "invalid_speed_mode"), false
	}
	return modelName, nil, true
}

func CoverPlusActionToNormalAction(midjRequest *dto.MidjourneyRequest) *dto.MidjourneyResponse {
	// "customId": "MJ::JOB::upsample::2::3dbbd469-36af-4a0f-8f02-df6c579e7011"
	customId := midjRequest.CustomId
	if customId == "" {
		return MidjourneyErrorWrapper(constant.MjRequestError, "custom_id_is_required")
	}
	splits := strings.Split(customId, "::")
	if len(splits) < 2 || (splits[1] == "JOB" && len(splits) < 3) {
		return MidjourneyErrorWrapper(constant.MjRequestError, "unknown_action")
	}
	var action string
	if splits[1] == "JOB" {
		action = splits[2]
	} else {
		action = splits[1]
	}

	if action == "" {
		return MidjourneyErrorWrapper(constant.MjRequestError, "unknown_action")
	}
	if (strings.Contains(action, "upsample") || action == "variation") && len(splits) < 4 {
		return MidjourneyErrorWrapper(constant.MjRequestError, "index_parse_failed")
	}
	if strings.Contains(action, "upsample") {
		index, err := strconv.Atoi(splits[3])
		if err != nil {
			return MidjourneyErrorWrapper(constant.MjRequestError, "index_parse_failed")
		}
		midjRequest.Index = index
		midjRequest.Action = constant.MjActionUpscale
	} else if strings.Contains(action, "variation") {
		midjRequest.Index = 1
		if action == "variation" {
			index, err := strconv.Atoi(splits[3])
			if err != nil {
				return MidjourneyErrorWrapper(constant.MjRequestError, "index_parse_failed")
			}
			midjRequest.Index = index
			midjRequest.Action = constant.MjActionVariation
		} else if action == "low_variation" {
			midjRequest.Action = constant.MjActionLowVariation
		} else if action == "high_variation" {
			midjRequest.Action = constant.MjActionHighVariation
		}
	} else if strings.Contains(action, "pan") {
		midjRequest.Action = constant.MjActionPan
		midjRequest.Index = 1
	} else if strings.Contains(action, "reroll") {
		midjRequest.Action = constant.MjActionReRoll
		midjRequest.Index = 1
	} else if action == "Outpaint" {
		midjRequest.Action = constant.MjActionZoom
		midjRequest.Index = 1
	} else if action == "CustomZoom" {
		midjRequest.Action = constant.MjActionCustomZoom
		midjRequest.Index = 1
	} else if action == "Inpaint" {
		midjRequest.Action = constant.MjActionInPaint
		midjRequest.Index = 1
	} else {
		return MidjourneyErrorWrapper(constant.MjRequestError, "unknown_action:"+customId)
	}
	return nil
}

func ConvertSimpleChangeParams(content string) *dto.MidjourneyRequest {
	split := strings.Fields(content)
	if len(split) != 2 {
		return nil
	}

	action := strings.ToLower(split[1])
	if action != "r" && len(action) != 2 {
		return nil
	}
	changeParams := &dto.MidjourneyRequest{}
	changeParams.TaskId = split[0]

	if action[0] == 'u' {
		changeParams.Action = "UPSCALE"
	} else if action[0] == 'v' {
		changeParams.Action = "VARIATION"
	} else if action == "r" {
		changeParams.Action = "REROLL"
		return changeParams
	} else {
		return nil
	}

	index, err := strconv.Atoi(action[1:2])
	if err != nil || index < 1 || index > 4 {
		return nil
	}
	changeParams.Index = index
	return changeParams
}

func shouldForwardMidjourneySpeedMode(fullRequestURL string) bool {
	parsedURL, err := url.Parse(fullRequestURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsedURL.Hostname(), "ai.t8star.org")
}

// RecordMidjourneyPolicyResponse distinguishes accepted tasks from errors inside
// HTTP 200 responses. Only a confirmed rejection permits failover;
// an ambiguous transport failure must never create a duplicate task.
func RecordMidjourneyPolicyResponse(c *gin.Context, response *dto.MidjourneyResponseWithStatusCode, requestErr error) bool {
	if response == nil {
		response = MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "empty_response", http.StatusBadGateway)
	}
	accepted := requestErr == nil && response.StatusCode == http.StatusOK && (response.Response.Code == 1 || response.Response.Code == 21 || response.Response.Code == 22)
	if accepted {
		properties, _ := response.Response.Properties.(map[string]any)
		if properties["status"] != "FAILURE" {
			return true
		}
	}
	state := RequestPolicy(c)
	event := PolicyEvent{ChannelID: c.GetInt("channel_id"), Status: response.StatusCode, ErrorCode: strconv.Itoa(response.Response.Code), ErrorSource: "upstream", Decision: PolicyDecision{Action: "failure", Reason: "upstream_failure", Source: "upstream"}}
	state.AddEvent(event)
	if requestErr == nil && (response.Response.UpstreamQuotaExhausted || response.Response.RetryableRejection) {
		// The controller records the routing decision after applying the retry
		// budget, task affinity and automatic-disable settings.
		return false
	}
	event.Decision, event.Health = PolicyDecision{Action: "stop", Reason: "non_retryable_error", Source: "system"}, "unchanged"
	if accepted {
		event.Decision.Reason = "task_accepted"
	}
	state.AddEvent(event)
	return false
}

// A policy denial is final, even if the provider reports it as a generic error.
func MidjourneyPolicyDenied(reason string) bool {
	if common.ShouldStopRetryForSafety("", reason) {
		return true
	}
	switch common.ClassifyPublicError("", reason, 0, false).Code {
	case "content_policy_violation", "copyright_violation", "request_cancelled", "input_too_large":
		return true
	}
	lower := strings.ToLower(reason)
	for _, word := range []string{"moderation", "moderator", "unsafe", "banned", "blocked", "safety", "policy", "community guidelines", "restricted", "nsfw", "sensitive", "prohibited", "inappropriate", "prompt rejected", "审核", "违规", "敏感", "违禁", "不合规", "禁止", "拦截", "安全", "取消", "cancel"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

var midjourneyQuotaErrorPattern = regexp.MustCompile(`(?i)(^|[^a-z0-9_])quota_not_enough($|[^a-z0-9_])`)

// midjourneyRejection accepts native MJ errors and gateway error envelopes.
// Inspect only error fields, never prompts, properties or arbitrary response text.
func midjourneyRejection(body []byte, status int) *dto.MidjourneyResponse {
	var envelope struct {
		Code        any    `json:"code"`
		Description string `json:"description"`
		Message     string `json:"message"`
		Result      any    `json:"result"`
		TaskID      any    `json:"taskId"`
		ID          any    `json:"id"`
		Error       struct {
			Code    string `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if common.Unmarshal(body, &envelope) != nil {
		return nil
	}
	switch fmt.Sprint(envelope.Code) {
	case "1", "21", "22", "24":
		return nil
	}
	if (envelope.Result != nil && envelope.Result != "") || (envelope.TaskID != nil && envelope.TaskID != "") || (envelope.ID != nil && envelope.ID != "") {
		return nil // A task reference makes replay unsafe, even with an error message.
	}
	reason := strings.Join([]string{envelope.Description, envelope.Message, envelope.Error.Message}, " ")
	if MidjourneyPolicyDenied(reason + " " + envelope.Error.Code + " " + envelope.Error.Type) {
		return nil
	}
	lower := strings.ToLower(reason)
	if !strings.EqualFold(fmt.Sprint(envelope.Code), "quota_not_enough") &&
		!strings.EqualFold(envelope.Error.Code, "quota_not_enough") &&
		!strings.EqualFold(envelope.Error.Type, "quota_not_enough") &&
		!midjourneyQuotaErrorPattern.MatchString(reason) &&
		!strings.Contains(lower, "credit limit exhausted") && !strings.Contains(lower, "credit limit insufficient") {
		code, _ := strconv.Atoi(fmt.Sprint(envelope.Code))
		transient := code == 3 || code == 23 || code == 30 ||
			((status == http.StatusTooManyRequests || status == http.StatusUnauthorized ||
				status == http.StatusServiceUnavailable || status == http.StatusInternalServerError) &&
				strings.TrimSpace(reason) != "" && (code != 0 || envelope.Error.Message != "")) ||
			(strings.Contains(lower, "--version") && (strings.Contains(lower, "无效") || strings.Contains(lower, "invalid")))
		for _, marker := range []string{"no available account", "no available channel", "queue full", "rate limit", "too many requests", "insufficient balance", "service unavailable", "unsupported version", "invalid parameter value: --version", "队列已满", "无可用", "余额不足", "版本不支持"} {
			transient = transient || strings.Contains(lower, marker)
		}
		if !transient {
			return nil
		}
		if code == 0 {
			code = constant.MjRequestError
		}
		return &dto.MidjourneyResponse{Code: code, Description: strings.TrimSpace(reason), RetryableRejection: true}
	}
	reason = strings.TrimSpace(reason)
	if !midjourneyQuotaErrorPattern.MatchString(reason) {
		reason = "quota_not_enough: " + reason
	}
	return &dto.MidjourneyResponse{Code: constant.MjRequestError, Description: reason, UpstreamQuotaExhausted: true}
}

func DoMidjourneyHttpRequest(c *gin.Context, timeout time.Duration, fullRequestURL string) (*dto.MidjourneyResponseWithStatusCode, []byte, error) {
	var nullBytes []byte
	// Apply gateway filters before retaining the payload for failover.
	var mapResult map[string]any
	// if get request, no need to read request body
	if c.Request.Method != "GET" {
		err := common.DecodeJson(c.Request.Body, &mapResult)
		if err != nil {
			return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "read_request_body_failed", http.StatusInternalServerError), nullBytes, err
		}
		if id := c.GetString("mj_upstream_task_id"); id != "" {
			if _, ok := mapResult["taskId"]; ok {
				mapResult["taskId"] = id
			}
			if c.GetBool("mj_simple_change") {
				content, _ := mapResult["content"].(string)
				if fields := strings.Fields(content); len(fields) == 2 {
					mapResult["content"] = id + " " + fields[1]
				}
			}
		}
		if !setting.MjAccountFilterEnabled {
			delete(mapResult, "accountFilter")
		}
		if !setting.MjNotifyEnabled {
			delete(mapResult, "notifyHook")
		}
		if !shouldForwardMidjourneySpeedMode(fullRequestURL) {
			delete(mapResult, "speedMode")
		}
	}
	if setting.MjModeClearEnabled {
		if prompt, ok := mapResult["prompt"].(string); ok {
			prompt = strings.Replace(prompt, "--fast", "", -1)
			prompt = strings.Replace(prompt, "--relax", "", -1)
			prompt = strings.Replace(prompt, "--turbo", "", -1)

			mapResult["prompt"] = prompt
		}
	}
	reqBody, err := common.Marshal(mapResult)
	if err != nil {
		return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "marshal_request_body_failed", http.StatusInternalServerError), nullBytes, err
	}
	if c.GetBool("mj_capture_submit") {
		c.Set("mj_submit_body", reqBody)
	}
	if c.Request.Body != nil {
		defer c.Request.Body.Close()
	}
	return sendMidjourneyRequest(c.Request.Context(), timeout, c.Request.Method, fullRequestURL, c.Request.Header, reqBody, common.GetContextKeyString(c, constant.ContextKeyChannelKey))
}

// ResubmitMidjourney reuses the sanitized submission, without entering the
// user-facing controller, reserving funds or creating a second public task.
func ResubmitMidjourney(ctx context.Context, channel *model.Channel, retry *model.MidjourneyRetryState) (*dto.MidjourneyResponseWithStatusCode, error) {
	key, _, keyErr := channel.GetNextEnabledKey()
	if keyErr != nil {
		return nil, keyErr
	}
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	resp, _, err := sendMidjourneyRequest(ctx, 60*time.Second, http.MethodPost, strings.TrimRight(channel.GetBaseURL(), "/")+retry.Path, headers, retry.Body, key)
	return resp, err
}

func sendMidjourneyRequest(parent context.Context, timeout time.Duration, method, fullRequestURL string, headers http.Header, reqBody []byte, auth string) (*dto.MidjourneyResponseWithStatusCode, []byte, error) {
	var nullBytes []byte
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	if method == http.MethodPost && strings.HasPrefix(fullRequestURL, XinfengBase+"/") {
		path, _, _ := strings.Cut(strings.TrimPrefix(fullRequestURL, XinfengBase), "?")
		return submitXinfeng(ctx, path, reqBody, auth)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullRequestURL, bytes.NewReader(reqBody))
	if err != nil {
		return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "create_request_failed", http.StatusInternalServerError), nullBytes, err
	}
	req.Header.Set("Content-Type", headers.Get("Content-Type"))
	req.Header.Set("Accept", headers.Get("Accept"))
	if auth != "" {
		auth = strings.TrimPrefix(auth, "Bearer ")
		req.Header.Set("mj-api-secret", auth)
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	resp, err := GetHttpClient().Do(req)
	if err != nil {
		common.SysLog(common.LogText("do request failed: %s", err.Error()))
		failure := MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "do_request_failed", http.StatusInternalServerError)
		// A connection failure before the first write is safe. A timeout or
		// disconnect while awaiting a response is not proof of rejection.
		var requestErr *url.Error
		var op *net.OpError
		if errors.As(err, &requestErr) && requestErr.URL == req.URL.String() && errors.As(err, &op) && op.Op == "dial" && parent.Err() == nil {
			failure.Response.RetryableRejection = true
			return failure, nullBytes, nil
		}
		return failure, nullBytes, err
	}
	defer CloseResponseBodyGracefully(resp)
	statusCode := resp.StatusCode
	var midjResponse dto.MidjourneyResponse
	var midjourneyUploadsResponse dto.MidjourneyUploadResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "read_response_body_failed", statusCode), nullBytes, err
	}
	if len(responseBody) == 0 {
		return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "empty_response_body", statusCode), responseBody, nil
	} else {
		if rejection := midjourneyRejection(responseBody, statusCode); rejection != nil {
			return &dto.MidjourneyResponseWithStatusCode{StatusCode: statusCode, Response: *rejection}, responseBody, nil
		}
		err = common.Unmarshal(responseBody, &midjResponse)
		if err != nil {
			err2 := common.Unmarshal(responseBody, &midjourneyUploadsResponse)
			if err2 != nil {
				return MidjourneyErrorWithStatusCodeWrapper(constant.MjErrorUnknown, "unmarshal_response_body_failed", statusCode), responseBody, err
			}
		}
	}
	//for k, v := range resp.Header {
	//	c.Writer.Header().Set(k, v[0])
	//}
	return &dto.MidjourneyResponseWithStatusCode{
		StatusCode: statusCode,
		Response:   midjResponse,
	}, responseBody, nil
}
