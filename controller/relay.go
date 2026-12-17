package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime", "responses"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol TODO add other protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

type taskSubmissionOutcome struct {
	Result    *relay.TaskSubmitResult
	Task      *model.Task
	RelayInfo *relaycommon.RelayInfo
}

type taskSubmitAttempt func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *taskdto.TaskError)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	case relayconstant.RelayModeAlphaSearch:
		err = relay.AlphaSearchHelper(c, info)
	case relayconstant.RelayModeToolsSearch, relayconstant.RelayModeToolsFetch:
		err = relay.DeepSeekToolsHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {

	requestId := c.GetString(common.RequestIdKey)
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
		textPolicy  *model.RequestPolicySnapshot
	)

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			helper.WssError(c, ws, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()).ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			service.RecordRequestPolicyTermination(c, newAPIError)
			logger.LogError(c, common.LogText("relay error: %s", common.LocalLogPreview(newAPIError.Error())))
			if c.GetInt("role") < common.RoleAdminUser {
				publicError := common.ClassifyPublicError(string(newAPIError.GetErrorCode()), newAPIError.Error(), newAPIError.StatusCode,
					newAPIError.GetErrorType() == types.ErrorTypeNewAPIError, common.PublicErrorSensitiveValues(c)...)
				newAPIError = types.NewOpenAIError(
					errors.New(common.MessageWithRequestId(publicError.Summary(), requestId)),
					types.ErrorCode(publicError.Code), publicError.StatusCode,
				)
			} else {
				newAPIError.SetMessage(common.MessageWithRequestId(newAPIError.Error(), requestId))
			}
			upstreamURLs := common.UpstreamAddresses(c)
			if relayFormat != types.RelayFormatOpenAIRealtime && c.Writer.Written() &&
				strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				writeRelayStreamError(c, relayFormat, newAPIError, textPolicy != nil)
				return
			}
			if relayFormat != types.RelayFormatOpenAIRealtime {
				c.Header("Content-Type", "application/json; charset=utf-8")
			}
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				helper.WssError(c, ws, newAPIError.ToOpenAIError(upstreamURLs...))
			case types.RelayFormatClaude:
				claudeError := newAPIError.ToClaudeError()
				c.JSON(newAPIError.StatusCode, gin.H{
					"type":  "error",
					"error": gin.H{"type": claudeError.Type, "message": claudeError.Message, "code": newAPIError.GetErrorCode()},
				})
			default:
				c.JSON(newAPIError.StatusCode, gin.H{
					"error": newAPIError.ToOpenAIError(upstreamURLs...),
				})
			}
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		// Map "request body too large" to 413 so clients can handle it correctly
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
		}
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}

	defer func() {
		recovered := recover()
		resultErr := newAPIError
		if recovered != nil {
			resultErr = types.NewError(fmt.Errorf("relay panic: %v", recovered), types.ErrorCodeBadResponse)
		}
		if textPolicy != nil {
			recordTextStreamResult(c, relayInfo, resultErr)
		}
		if relayFormat != types.RelayFormatOpenAIRealtime {
			perfmetrics.RecordRelayResult(c.Request.Context(), relayInfo, resultErr)
		}
		if recovered != nil {
			panic(recovered)
		}
	}()

	// Keep a single immutable policy for heartbeat and retry even if the
	// operator saves changes while this request is being prepared.
	if policy := model.CurrentRequestPolicy(); configureTextStream(c, relayInfo, policy.TextStream) {
		textPolicy = policy
	}
	var stopPreparationPing func()
	if relayFormat == types.RelayFormatClaude && relayInfo.IsStream && !relayInfo.DisablePing && operation_setting.GetGeneralSetting().PingIntervalEnabled {
		// Preserve the operator's existing Claude preparation keepalive. Join
		// it before beginning the request-local upstream heartbeat schedule.
		general := operation_setting.GetGeneralSetting()
		stopPreparationPing = helper.StartStreamKeepAlive(c, time.Duration(general.PingIntervalSeconds)*time.Second)
		defer stopPreparationPing()
	}

	if newAPIError = relay.EstimateRequestBilling(c, relayInfo); newAPIError != nil {
		return
	}

	priceData := relayInfo.PriceData
	if relay.IsAsyncCompatibleImageRequest(c, relayFormat) {
		if !common.GetAsyncImageInternalTaskEnabled() {
			newAPIError = types.NewErrorWithStatusCode(fmt.Errorf("async image task acceptance is disabled"), types.ErrorCodeInvalidRequest, http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = relay.SubmitInternalAsyncCompatibleImageTask(c, relayInfo, request, relayFormat)
		}
		return
	}
	if relayFormat == types.RelayFormatOpenAIImage && relay.IsAsyncImageRequest(c) && common.GetAsyncImageInternalTaskEnabled() {
		imageReq, ok := request.(*dto.ImageRequest)
		if !ok {
			newAPIError = types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected dto.ImageRequest, got %T", request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			return
		}
		newAPIError = relay.SubmitInternalAsyncImageTask(c, relayInfo, imageReq)
		return
	}
	if relayFormat == types.RelayFormatGemini && common.GetAsyncImageInternalTaskEnabled() {
		geminiReq, ok := request.(*dto.GeminiChatRequest)
		if !ok {
			newAPIError = types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected dto.GeminiChatRequest, got %T", request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			return
		}
		if relay.IsAsyncGeminiImageRequest(c, geminiReq) {
			newAPIError = relay.SubmitInternalAsyncGeminiImageTask(c, relayInfo, geminiReq)
			return
		}
	}

	// Image responses may be provider-native asynchronous tasks. Reserve funds
	// durably before submission; a 202 must never become final consumption.
	if relayFormat == types.RelayFormatOpenAIImage {
		relayInfo.ForcePreConsume = true
	}
	if priceData.FreeModel {
		logger.LogInfo(c, fmt.Sprintf("模型 %s 免费，跳过预扣费", relayInfo.OriginModelName))
	} else {
		newAPIError = service.PreConsumeBilling(c, priceData.QuotaToPreConsume, relayInfo)
		if newAPIError != nil {
			return
		}
	}

	defer func() {
		newAPIError = relay.RefundFailedRequestBilling(c, relayInfo, newAPIError)
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil

	service.InitializeMediaRetry(c, relayInfo)
	if textPolicy != nil && stopPreparationPing != nil {
		stopPreparationPing()
		if c.Writer.Written() {
			relayInfo.TextStreamLastPing = time.Now()
		}
	}
	cycle := relayRetryCycle(c, textPolicy, time.Now())
	budget := cycle.Budget
	retryParam.Cycle = cycle
	remainingRetries := func(next int) int {
		limit := budget.MaxRetries
		if textPolicy == nil {
			limit = common.RetryTimes
		}
		return budget.Remaining(limit-retryParam.GetRetry()+next, len(c.GetStringSlice("use_channel")), time.Now())
	}
	for firstAttempt := true; firstAttempt || remainingRetries(1) > 0; retryParam.IncreaseRetry() {
		firstAttempt = false
		cycle.History = c.GetStringSlice("use_channel")
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			newAPIError = types.NewErrorWithStatusCode(requestErr, types.ErrorCodeDoRequestFailed, http.StatusRequestTimeout, types.ErrOptionWithSkipRetry())
			break
		}
		relayInfo.StreamStatus = nil
		relayInfo.PerformanceBusinessRejection = false
		relayInfo.PerformanceOutputTokens = 0
		relayInfo.RetryIndex = retryParam.GetRetry()
		channel, channelErr := getChannel(c, relayInfo, retryParam)
		if channelErr != nil {
			if channelErr != relayInfo.LastError {
				logger.LogError(c, channelErr.Error())
			}
			newAPIError = channelErr
			break
		}
		if len(cycle.History) > 0 && budget.Remaining(1, len(cycle.History), time.Now()) == 0 {
			break
		}
		service.AppendUsedChannel(c, channel.Id)
		if billingErr := service.PrepareTieredBillingForSelectedGroup(c, relayInfo); billingErr != nil {
			newAPIError = billingErr
			break
		}

		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		switch relayFormat {
		case types.RelayFormatOpenAIRealtime:
			newAPIError = relay.WssHelper(c, relayInfo)
		case types.RelayFormatClaude:
			newAPIError = relay.ClaudeHelper(c, relayInfo)
		case types.RelayFormatGemini:
			newAPIError = geminiRelayHandler(c, relayInfo)
		default:
			newAPIError = relayHandler(c, relayInfo)
		}

		if newAPIError == nil {
			service.MarkRequestPolicySuccess(c, relayInfo.StreamStatus)
			relayInfo.LastError = nil
			return
		}

		newAPIError = service.NormalizeViolationFeeError(newAPIError)
		relayInfo.LastError = newAPIError

		decision := service.DecideRelayRetry(c, newAPIError, remainingRetries(0))
		if textPolicy != nil && decision.Action == "retry" && !service.CanRetryTextStream(c, relayInfo, newAPIError) {
			decision = service.PolicyDecision{Action: "stop", Reason: "non_retryable_error", Source: "system"}
		}
		service.RecordPolicyFailure(c, channel.Id, newAPIError, decision)
		processChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError, relayInfo)

		if decision.Action != "retry" {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := common.LogText("retry: %s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
}

func writeRelayStreamError(c *gin.Context, format types.RelayFormat, apiError *types.NewAPIError, textStream bool) {
	// 心跳提交响应头后，最终错误继续通过同一个流返回。
	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
	beforeFirstEvent := status == nil
	if status == nil {
		status = relaycommon.NewStreamStatus()
		common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
	}
	status.MarkFailed(string(apiError.GetErrorCode()), string(apiError.GetErrorType()), apiError.StatusCode)
	upstreamURLs := common.UpstreamAddresses(c)
	if format == types.RelayFormatClaude {
		_ = helper.ClaudeData(c, dto.ClaudeResponse{Type: "error", Error: apiError.ToClaudeError(upstreamURLs...)})
		return
	}
	if textStream && beforeFirstEvent && format == types.RelayFormatOpenAIResponses {
		// A comment committed the headers. Responses clients expect a typed
		// error event, not a Chat Completions [DONE] terminator.
		public := apiError.ToOpenAIError(upstreamURLs...)
		event := dto.ResponsesStreamResponse{
			Type: "error", Message: public.Message, Code: string(apiError.GetErrorCode()),
			Param: public.Param, SequenceNumber: common.GetPointer(0),
		}
		if payload, err := common.Marshal(event); err == nil {
			_ = helper.ResponseChunkData(c, event, string(payload))
			return
		}
	}
	_ = helper.ObjectData(c, gin.H{"error": apiError.ToOpenAIError(upstreamURLs...)})
	helper.Done(c)
}

// CountClaudeTokens implements Anthropic's token-counting utility endpoint.
// It deliberately skips upstream generation and billing; callers use this
// endpoint to size prompts before creating a Message.
func CountClaudeTokens(c *gin.Context) {
	request, err := helper.GetAndValidateClaudeRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "invalid_request_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	info := relaycommon.GenRelayInfoClaude(c, request)
	inputTokens, err := service.CountRequestToken(c, request.GetTokenCountMeta(), info)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "api_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"input_tokens": inputTokens})
}

func addUsedChannel(c *gin.Context, channelId int) {
	useChannel := c.GetStringSlice("use_channel")
	useChannel = append(useChannel, fmt.Sprintf("%d", channelId))
	c.Set("use_channel", useChannel)
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	if info.ChannelMeta == nil {
		autoBan := c.GetBool("auto_ban")
		autoBanInt := 1
		if !autoBan {
			autoBanInt = 0
		}
		channel := &model.Channel{
			Id:      c.GetInt("channel_id"),
			Type:    c.GetInt("channel_type"),
			Name:    c.GetString("channel_name"),
			AutoBan: &autoBanInt,
		}
		service.RequestPolicy(c).BeginAttempt(channel, info.UsingGroup)
		return channel, nil
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannel(retryParam)
	if err != nil {
		return nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayRetryGetChannelFailed, map[string]any{"Group": selectGroup, "Model": info.OriginModelName, "Error": err.Error()})), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		if retryParam.Cycle != nil && retryParam.Cycle.SingleRound && info.LastError != nil {
			// Exhausting distinct channels must not hide the provider's last failure.
			return nil, info.LastError
		}
		return nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayRetryNoAvailableChannel, map[string]any{"Group": selectGroup, "Model": info.OriginModelName})), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(c, info)

	service.RequestPolicy(c).BeginAttempt(channel, selectGroup)
	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName)
	if newAPIError != nil {
		return nil, newAPIError
	}
	return channel, nil
}

func shouldRetry(c *gin.Context, err *types.NewAPIError, retryTimes int) bool {
	return service.ShouldRetryRelayError(c, err, retryTimes)
}

func processChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo) {
	logger.LogError(c, fmt.Sprintf("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.MaskSensitiveErrorWithStatusCode())))
	// 不要使用context获取渠道信息，异步处理时可能会出现渠道信息不一致的情况
	// do not use context to get channel info, there may be inconsistent channel info when processing asynchronously
	if service.ShouldDisableChannelForRequest(c, channelError.ChannelId, err) && channelError.AutoBan {
		gopool.Go(func() {
			service.DisableChannel(channelError, err.MaskSensitiveErrorWithStatusCode())
		})
	}

	if constant.ErrorLogEnabled && types.IsRecordErrorLog(err) && !c.GetBool(suppressRelayErrorLogContextKey) {
		// 保存错误日志到mysql中
		userId := c.GetInt("id")
		tokenName := c.GetString("token_name")
		modelName := c.GetString("original_model")
		tokenId := c.GetInt("token_id")
		userGroup := c.GetString("group")
		other := model.NewLogOther()
		if c.Request != nil && c.Request.URL != nil {
			other.SetPublic("request_path", c.Request.URL.Path)
		}
		other.SetPublic("error_type", err.GetErrorType())
		other.SetPublic("error_code", err.GetErrorCode())
		other.SetPublic("status_code", err.StatusCode)
		service.AppendRelayLogAdminInfo(c, relayInfo, other)
		service.AppendResponseModelLogInfo(relayInfo, other)
		service.AppendTaskPluginContextAuditInfo(c, other)
		if c.GetBool(asyncImageWorkerContextKey) {
			retryPath := c.GetStringSlice("async_channel_retry_path")
			if len(retryPath) == 0 {
				retryPath = c.GetStringSlice("use_channel")
			}
			other.SetPublic("is_task", true)
			other.SetPublic("async_task", true)
			other.SetPublic("task_id", c.GetString(common.RequestIdKey))
			other.SetAdmin("async_channel_retry_path", retryPath)
		}
		startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
		if startTime.IsZero() {
			startTime = time.Now()
		}
		useTimeSeconds := int(time.Since(startTime).Seconds())
		model.RecordErrorLog(c, userId, channelError.ChannelId, modelName, tokenName, err.MaskSensitiveErrorWithStatusCode(), tokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), userGroup, other)
	}

}

func RelayMidjourney(c *gin.Context) {
	policy := service.RequestPolicy(c)
	defer func() {
		if policy.Attempts > 0 && !policy.Successful {
			service.RecordRequestPolicyTermination(c, types.NewErrorWithStatusCode(errors.New("Midjourney submission failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway, types.ErrOptionWithSkipRetry()))
		}
	}()
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", err.Error()),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *taskdto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relayMidjourneyWithRetry(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		policy.Successful = false
		statusCode := respondMidjourneyError(c, mjErr)
		channelId := c.GetInt("channel_id")
		logger.LogError(c, common.LogText("relay error (channel #%d, status code %d): %s", channelId, statusCode, fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)))
	}
}

func relayMidjourneyWithRetry(c *gin.Context, info *relaycommon.RelayInfo) *taskdto.MidjourneyResponse {
	constraints := service.GetChannelConstraints(c)
	var submission relay.MidjourneySubmission
	defer submission.Refund(c)
	for {
		mjErr := submission.Submit(c, info)
		if mjErr == nil || !(mjErr.UpstreamQuotaExhausted || mjErr.RetryableRejection) {
			return mjErr
		}

		channelID := c.GetInt("channel_id")
		errorCode := "midjourney_rejected"
		if mjErr.UpstreamQuotaExhausted {
			errorCode = "quota_not_enough"
		}
		service.RecordAutoSwitchRequestResult(c, false, types.NewOpenAIError(errors.New(errorCode), types.ErrorCode(errorCode), http.StatusServiceUnavailable))
		event := service.PolicyEvent{ChannelID: channelID, ErrorCode: errorCode, ErrorSource: "upstream", Health: "unchanged",
			Decision: service.PolicyDecision{Action: "retry", Reason: "upstream_failure", Source: "upstream"}}
		if mjErr.UpstreamQuotaExhausted && common.AutomaticDisableChannelEnabled {
			channel, err := model.GetChannelById(channelID, true)
			if err != nil {
				logger.LogError(c, fmt.Sprintf("load exhausted Midjourney channel #%d: %s", channelID, err))
			} else if channel.GetAutoBan() {
				service.DisableChannel(*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), true), "quota_not_enough")
				event.Health = "channel_disable_requested"
				if channel.ChannelInfo.IsMultiKey {
					event.Health = "key_disable_requested"
				}
			}
		}

		// Only independent submissions may change providers. Actions on an
		// existing task require that task's original upstream account.
		var request taskdto.MidjourneyRequest
		bodyErr := common.UnmarshalBodyReusable(c, &request)
		independent := bodyErr == nil && service.IndependentMidjourneyRequest(info.RelayMode, &request)
		_, pinned, _ := constraints.ResolvedPin()
		switch {
		case !independent || pinned:
			event.Decision = service.PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}
		case service.ShouldSkipRetryAfterChannelAffinityFailure(c):
			event.Decision = service.PolicyDecision{Action: "stop", Reason: "strict_session", Source: "session_rule"}
		case c.Request.Context().Err() != nil:
			event.Decision = service.PolicyDecision{Action: "stop", Reason: "non_retryable_error", Source: "system"}
		case service.MediaRetry(c) != nil:
			event.Decision = service.DecideMediaRetry(c, channelID, errorCode, mjErr.Description)
		case submission.Cycle.Budget.Remaining(common.RetryTimes-info.RetryIndex, info.RetryIndex+1, time.Now()) <= 0:
			event.Decision = service.PolicyDecision{Action: "stop", Reason: "attempt_budget_exhausted", Source: "global"}
		}
		service.RequestPolicy(c).AddEvent(event)
		if event.Decision.Action != "retry" {
			return mjErr
		}

		submission.Cycle.History = c.GetStringSlice("use_channel")
		channel, group, err := service.CacheGetRandomSatisfiedChannel(&service.RetryParam{
			Ctx: c, TokenGroup: info.TokenGroup, ModelName: info.OriginModelName, RequestPath: c.Request.URL.Path,
			Cycle: &submission.Cycle,
		})
		if err != nil || channel == nil {
			service.RequestPolicy(c).AddEvent(service.PolicyEvent{ChannelID: channelID,
				Decision: service.PolicyDecision{Action: "stop", Reason: "no_available_channel", Source: "routing"}})
			return mjErr
		}
		if c.Request.Context().Err() != nil || submission.Cycle.Budget.Remaining(common.RetryTimes-info.RetryIndex, info.RetryIndex+1, time.Now()) <= 0 {
			service.ReleaseAutoSwitchAttempt(c)
			return mjErr
		}
		if channelErr := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName); channelErr != nil {
			service.ReleaseAutoSwitchAttempt(c)
			return service.MidjourneyErrorWrapper(constant.MjRequestError, "get_channel_info_failed")
		}
		info.UsingGroup = group
		info.RetryIndex++
	}
}

func respondMidjourneyError(c *gin.Context, mjErr *taskdto.MidjourneyResponse) int {
	statusCode := http.StatusBadRequest
	if mjErr.UpstreamQuotaExhausted || mjErr.RetryableRejection {
		statusCode = http.StatusServiceUnavailable
	}
	if mjErr.Code == 30 {
		statusCode = http.StatusTooManyRequests
	}
	service.WriteMidjourneyError(c, mjErr, statusCode, nil)
	return c.Writer.Status()
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	// The web fallback may already have applied static-asset cache headers.
	// A missing API or asset can appear after an upgrade; never cache its 404.
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

// RelayTaskPluginEndpoint keeps unclaimed shared-endpoint traffic on its
// existing handler while claimed requests enter the generation-pinned
// host-owned protocol bridge.
func RelayTaskPluginEndpoint(c *gin.Context, fallback gin.HandlerFunc) {
	pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint)
	if !exists {
		fallback(c)
		return
	}
	pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint)
	if !ok || pinned.Plugin == nil || pinned.Generation == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": gin.H{
				"message": "Task protocol request failed",
				"type":    "new_api_error",
				"code":    "task_protocol_error",
			},
		})
		return
	}
	switch pinned.Protocol {
	case "openai_responses":
		serveTaskPluginProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	case pluginruntime.ProtocolOpenAIImage:
		serveTaskPluginImageProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	default:
		fallback(c)
	}
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

func RelayTask(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskSubmissionError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if action := c.GetString("task_action"); action != "" {
		relayInfo.Action = action
	}

	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	if taskErr := relay.ApplyOriginTaskAffinity(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	if relayInfo.Action == "audio_generation" && (c.Query("async") == "true" || c.Query("async") == "1") {
		enqueueTaskPluginAudio(c, relayInfo)
		return
	}

	outcome, taskErr := executeTaskSubmission(c, relayInfo)
	if taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	presentTaskSubmission(c, outcome)
}

// executeTaskSubmission owns the retry, billing, and persistence lifecycle.
// It deliberately performs no client response writes so JSON and protocol
// presenters share the same durable task barrier. Its cancellation semantics
// come from c.Request.Context: native task endpoints use the client context,
// while the Responses bridge supplies an independently bounded context.
func executeTaskSubmission(c *gin.Context, relayInfo *relaycommon.RelayInfo) (*taskSubmissionOutcome, *taskdto.TaskError) {
	return executeTaskSubmissionWith(c, relayInfo, relay.RelayTaskSubmit)
}

func executeTaskSubmissionWith(
	c *gin.Context,
	relayInfo *relaycommon.RelayInfo,
	submit taskSubmitAttempt,
) (*taskSubmissionOutcome, *taskdto.TaskError) {
	policy := service.RequestPolicy(c)
	defer service.ReleaseAutoSwitchAttempt(c)
	service.InitializeMediaRetry(c, relayInfo)
	videoRetry, captureErr := captureVideoTaskRetry(c, relayInfo)
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	diagnostics.start(relayInfo)
	var result *relay.TaskSubmitResult
	completed := false
	var acceptedHealth *model.ChannelAutoSwitchTicket
	var taskErr *taskdto.TaskError
	durable := false
	inlineResultAvailable := false
	retainRetryBody := false
	stage := "start"
	defer func() {
		if videoRetry != nil && videoRetry.BodyRef != nil && !retainRetryBody {
			if err := model.DeleteTaskRetryBody(context.WithoutCancel(c.Request.Context()), videoRetry.BodyRef); err != nil {
				logger.LogWarn(c, "release unused retry request snapshot: "+err.Error())
			}
		}
		// The client of a relayed event stream already holds the vendor's
		// work, so the submission is billed instead of refunded.
		if !durable && !inlineResultAvailable && relayInfo.Billing != nil && !c.Writer.Written() {
			diagnostics.refund(stage)
			relayInfo.Billing.Refund(c)
		}
	}()
	if captureErr != nil {
		if common.IsRequestBodyTooLargeError(captureErr) {
			return nil, service.TaskErrorWrapperLocal(captureErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
		}
		return nil, service.TaskErrorWrapperLocal(captureErr, "retry_snapshot_failed", http.StatusInternalServerError)
	}
	stage = "before_attempt"
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_attempt", 0)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}

	budget := service.MediaRetryBudget(service.MediaRetry(c), time.Now())
	cycle := &service.ChannelRetryCycle{Enabled: service.MediaRetry(c) != nil || model.CurrentRequestPolicy().RetryCycleEnabled, Budget: budget}
	retryParam.Cycle = cycle
	for firstAttempt := true; firstAttempt || budget.Remaining(common.RetryTimes-retryParam.GetRetry()+1, len(c.GetStringSlice("use_channel")), time.Now()) > 0; retryParam.IncreaseRetry() {
		firstAttempt = false
		cycle.History = c.GetStringSlice("use_channel")
		stage = "select_channel"
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			diagnostics.cancelled("before_attempt", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			break
		}
		var channel *model.Channel

		if lockedCh, ok := relayInfo.LockedChannel.(*model.Channel); ok && lockedCh != nil {
			service.ReleaseAutoSwitchAttempt(c)
			channel = lockedCh
			policy.BeginAttempt(channel, relayInfo.UsingGroup)
			if retryParam.GetRetry() > 0 {
				if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
					taskErr = service.TaskErrorWrapperLocal(setupErr.Err, "setup_locked_channel_failed", http.StatusInternalServerError)
					break
				}
			}
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				logger.LogError(c, channelErr.Error())
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", channelErr.StatusCode)
				break
			}
		}
		diagnostics.attempt(retryParam.GetRetry()+1, channel, relayInfo.LockedChannel != nil)

		if len(cycle.History) > 0 && budget.Remaining(1, len(cycle.History), time.Now()) == 0 {
			break
		}
		service.AppendUsedChannel(c, channel.Id)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			stage = "read_body"
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		stage = "submit"
		relayInfo.RetryIndex = retryParam.GetRetry()
		if videoRetry != nil {
			videoRetry.AttemptStartedAtMS = time.Now().UnixMilli()
		}
		result, taskErr = submit(c, relayInfo)
		completed = taskErr == nil && result != nil && result.Immediate != nil && result.Immediate.Status == model.TaskStatusSuccess
		if taskErr == nil && result != nil {
			acceptedHealth = service.AutoSwitchAttempt(c)
			// An accepted job owns the probe even if local persistence or
			// billing later fails. Only a definite final result can complete it.
			service.DetachAutoSwitchAttempt(c)
			service.RecordAutoSwitchTaskResult(c, &model.Task{PrivateData: model.TaskPrivateData{AutoSwitch: acceptedHealth}}, result.Immediate)
		}
		if requestErr := c.Request.Context().Err(); requestErr != nil && !completed {
			diagnostics.cancelled("after_submit", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			service.RecordAutoSwitchTaskSubmissionFailure(c, taskErr)
			break
		}
		if taskErr == nil && result != nil && result.Immediate != nil && result.Immediate.Status == model.TaskStatusFailure && service.MediaRetry(c) != nil && !c.Writer.Written() {
			decision := service.DecideMediaRetry(c, channel.Id, "", result.Immediate.Reason)
			if decision.Action == "retry" {
				continue
			}
		}
		if taskErr == nil {
			diagnostics.attemptSucceeded(retryParam.GetRetry()+1, result)
			break
		}

		taskAPIError := taskSubmissionAPIError(taskErr)
		relayInfo.LastError = taskAPIError
		decision := decideTaskRetry(c, taskErr, budget.Remaining(common.RetryTimes-retryParam.GetRetry(), len(c.GetStringSlice("use_channel")), time.Now()))
		service.RecordAutoSwitchTaskSubmissionFailure(c, taskErr)
		service.RecordPolicyFailure(c, channel.Id, taskAPIError, decision)
		if !taskErr.LocalError {
			processChannelError(c,
				*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()),
				taskAPIError,
				relayInfo)
		}

		willRetry := decision.Action == "retry"
		diagnostics.attemptFailed(retryParam.GetRetry()+1, channel, taskErr, willRetry)
		if !willRetry {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := common.LogText("retry: %s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	if taskErr != nil {
		diagnostics.failed(stage, "task_error", taskErr, false)
		return nil, taskErr
	}
	if result == nil {
		service.DetachAutoSwitchAttempt(c)
		taskErr = service.TaskErrorWrapperLocal(errors.New("task submission returned no result"), "task_submit_failed", http.StatusInternalServerError)
		diagnostics.failed("submit", "missing_result", taskErr, false)
		return nil, taskErr
	}
	// Once the provider has completed paid work, finish the local durable
	// handoff even if the client's deadline expired during the POST.
	if completed {
		original := c.Request
		settleCtx, cancel := context.WithTimeout(context.WithoutCancel(original.Context()), 30*time.Second)
		c.Request = original.WithContext(settleCtx)
		defer func() { c.Request = original; cancel() }()
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_reserve", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	// Reserve any submit-time upward billing adjustment before persistence.
	// This keeps insertion failures fully refundable while ensuring settlement
	// after the barrier normally has a zero positive delta. A relayed event
	// stream is billed even when this reserve fails: settlement then charges
	// past the available quota, as it does for any usage above its reservation.
	finalReserveFailed := false
	if relayInfo.Billing != nil {
		stage = "reserve"
		diagnostics.reserve("reserve_start", result.Quota)
		if reserveErr := relayInfo.Billing.Reserve(result.Quota); reserveErr != nil {
			common.SysError("reserve adjusted task billing error: " + reserveErr.Error())
			finalReserveFailed = true
			if !c.Writer.Written() && !completed {
				taskErr = service.TaskErrorFromAPIError(types.NewError(reserveErr, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry()))
				diagnostics.failed("reserve", "insufficient_quota", taskErr, false)
				return nil, taskErr
			}
		} else {
			diagnostics.reserve("reserve_complete", result.Quota)
		}
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_insert", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	stage = "insert"
	task := model.InitTask(result.Platform, relayInfo)
	task.PrivateData.TransferExecutionID = c.GetString("transfer_execution_id")
	// Synchronous plugins finish their upstream work before this durable
	// barrier. Preserve the actual request start instead of timing the INSERT.
	if !relayInfo.StartTime.IsZero() && relayInfo.StartTime.Unix() <= task.SubmitTime {
		task.SubmitTime = relayInfo.StartTime.Unix()
		task.StartTime = task.SubmitTime
	}
	task.PrivateData.Execution = service.TaskExecutionSnapshotFromContext(c)
	if c.GetBool("native_task_adaptor") {
		task.PrivateData.Execution = nil
	}
	task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
	task.PrivateData.BillingSource = relayInfo.BillingSource
	task.PrivateData.SubscriptionId = relayInfo.SubscriptionId
	task.PrivateData.TokenId = relayInfo.TokenId
	task.PrivateData.NodeName = common.NodeName
	task.TokenName = c.GetString("token_name")
	task.PrivateData.BillingState = service.TaskBillingStatePending
	task.PrivateData.UsageAccountingMode = model.TaskUsageAccountingFinal
	task.PrivateData.PreConsumedQuota = result.Quota
	if finalReserveFailed {
		task.PrivateData.PreConsumedQuota = relayInfo.Billing.GetPreConsumedQuota()
	}
	task.PrivateData.ActualQuota = result.Quota
	task.PrivateData.BillingUpdatedAt = time.Now().Unix()
	task.PrivateData.ChannelRetryPath = append([]string(nil), c.GetStringSlice("use_channel")...)
	task.PrivateData.AutoSwitch = acceptedHealth
	task.PrivateData.MediaRetry = service.MediaRetry(c)
	if videoRetry != nil && (result.Immediate == nil || result.Immediate.Status != model.TaskStatusSuccess && result.Immediate.Status != model.TaskStatusFailure) {
		videoRetry.AcceptedAt = time.Now().Unix()
		videoRetry.Action = relayInfo.Action
		videoRetry.Attempt = len(task.PrivateData.ChannelRetryPath)
		if relayInfo.QuotaClamp != nil {
			videoRetry.RecordQuotaClamp(relayInfo.QuotaClamp)
			logger.LogWarn(c, fmt.Sprintf("video task %s quota saturated: %s", task.TaskID, relayInfo.QuotaClamp))
		}
		task.PrivateData.VideoRetry = videoRetry
	}
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelPrice:      relayInfo.PriceData.ModelPrice,
		FixedPriceUnit:  relayInfo.PriceData.FixedPriceUnit,
		GroupRatio:      relayInfo.PriceData.GroupRatioInfo.GroupRatio,
		ModelRatio:      relayInfo.PriceData.ModelRatio,
		OtherRatios:     relayInfo.PriceData.OtherRatios(),
		OriginModelName: relayInfo.OriginModelName,
		PerCallBilling:  common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		TieredSnapshot:  relayInfo.TieredBillingSnapshot,
	}
	task.Quota = result.Quota
	task.Data = result.TaskData
	if len(result.PluginState) > 0 {
		task.PrivateData.PluginState = result.PluginState
	}
	task.Action = relayInfo.Action
	if immediate := result.Immediate; immediate != nil {
		task.Status = model.TaskStatus(immediate.Status)
		task.Progress = immediate.Progress
		if immediate.Status == model.TaskStatusSuccess || immediate.Status == model.TaskStatusFailure {
			task.FinishTime = time.Now().Unix()
		}
		if immediate.Status == model.TaskStatusFailure {
			task.FailReason = immediate.Reason
		}
		if immediate.Status == model.TaskStatusSuccess && immediate.TokenUsage != nil {
			usage := immediate.TokenUsage
			task.PrivateData.PromptTokens = usage.PromptTokens
			task.PrivateData.CompletionTokens = usage.CompletionTokens
			task.PrivateData.TotalTokens = usage.TotalTokens
			task.PrivateData.UsageDetails = service.BuildTaskUsageDetails(usage)
		}
		if immediate.Url != "" {
			task.PrivateData.ResultURL = immediate.Url
		} else if immediate.Status == model.TaskStatusSuccess {
			task.PrivateData.ResultURL = taskcommon.BuildProxyURL(task.TaskID)
		}
	}
	// A native submit route may declare retainResult: false. It applies only
	// to immediate terminal results: the client receives the complete response
	// once, the upstream snapshot is never persisted, and the task is not
	// retrievable afterwards. An asynchronous result on such a route keeps its
	// snapshot because polling and retrieval need it. The OpenAI Images
	// protocol delivers its images inline in the same HTTP response, so its
	// immediate results follow the same rule; an asynchronous image task is
	// expected there and is polled inside the request.
	var insertOmits []string
	immediateTerminal := result.Immediate != nil && (result.Immediate.Status == model.TaskStatusSuccess || result.Immediate.Status == model.TaskStatusFailure)
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		pinned, ok := pinnedValue.(pluginruntime.PinnedRoute)
		if ok && pinned.Route.RetainResult != nil && !*pinned.Route.RetainResult {
			if immediateTerminal {
				task.PrivateData.ResultDiscarded = true
				insertOmits = append(insertOmits, "data")
			} else {
				logger.LogWarn(c, common.LogText("task plugin route %s %s declares retainResult: false but returned an asynchronous result; retaining task %s", pinned.Route.Method, pinned.Route.Path, task.TaskID))
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists && immediateTerminal {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == pluginruntime.ProtocolOpenAIImage {
			task.PrivateData.ResultDiscarded = true
			insertOmits = append(insertOmits, "data")
		}
	}
	diagnostics.insertStart(task)
	if insertErr := task.InsertWithContext(c.Request.Context(), insertOmits...); insertErr != nil {
		common.SysError(common.LogText("insert task error: %s", insertErr.Error()))
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to persist task"), "task_insert_failed", http.StatusInternalServerError)
		diagnostics.failed("insert", "database_error", taskErr, false)
		// An inline-only completed response is already in memory and its
		// consumer does not need a database row to retrieve the image.
		inlineResultAvailable = completed && task.PrivateData.ResultDiscarded && !c.Writer.Written()
		if c.Writer.Written() || inlineResultAvailable {
			if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
				logger.LogError(c, common.LogText("completed response accounting requires reconciliation: task=%s user=%d channel=%d quota=%d error=%s", task.TaskID, task.UserId, task.ChannelId, result.Quota, settleErr.Error()))
			} else {
				service.LogTaskConsumption(c, relayInfo, task)
			}
			if inlineResultAvailable {
				return &taskSubmissionOutcome{Result: result, Task: task, RelayInfo: relayInfo}, nil
			}
		}
		return nil, taskErr
	}
	durable = true
	retainRetryBody = task.PrivateData.VideoRetry != nil
	stage = "settle"
	diagnostics.durable(task)
	diagnostics.settleStart(task, result.Quota)

	if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
		common.SysError(common.LogText("settle task billing error: %s", settleErr.Error()))
		if relayInfo.Billing != nil {
			task.Quota = relayInfo.Billing.GetPreConsumedQuota()
			task.PrivateData.PreConsumedQuota = task.Quota
		}
		task.PrivateData.BillingError = "task submit settlement deferred"
		if persistErr := model.ApplyTaskBillingAccounting(task, 0, 0); persistErr != nil {
			logger.LogError(c, "persist deferred task settlement failed: "+persistErr.Error())
		} else if completed {
			// The pending charge and its actual amount are durable. Deliver the
			// existing result without claiming settlement or repeating the POST.
			task.Data = result.TaskData
			return &taskSubmissionOutcome{Result: result, Task: task, RelayInfo: relayInfo}, nil
		}
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to settle task billing"), "task_billing_settlement_failed", http.StatusInternalServerError)
		diagnostics.failed("settle", "billing_error", taskErr, true)
		return nil, taskErr
	}
	perfmetrics.RecordImmediateTaskResult(relayInfo, result.Immediate)
	if task.Status != model.TaskStatusFailure {
		service.MarkRequestPolicySuccess(c, nil)
	} else {
		policy.AddEvent(service.PolicyEvent{Decision: service.PolicyDecision{Action: "stop", Reason: "task_failed", Source: "upstream"}})
	}
	if task.PrivateData.VideoRetry != nil {
		// A replacement may use a different channel and price. Attribute usage
		// once on final completion, retaining the already-paid reservation.
		task.PrivateData.VideoRetry.Ready = true
		if _, err := task.UpdateWithStatus(task.Status); err != nil {
			logger.LogError(c, "enable video task retry failed: "+err.Error())
		}
	} else if err := service.LogTaskConsumption(c, relayInfo, task); err != nil {
		logger.LogError(c, "task usage accounting deferred until completion: "+err.Error())
	}
	if immediate := result.Immediate; immediate != nil && (task.Status == model.TaskStatusSuccess || task.Status == model.TaskStatusFailure) {
		adaptor := relay.GetTaskAdaptor(result.Platform)
		if adaptor != nil {
			if err := service.SettleTaskBillingOnComplete(c, adaptor, task, immediate); err != nil {
				logger.LogError(c, "immediate task billing settlement failed: "+err.Error())
			}
		}
	}
	// Settlement reloads the durable row. Inline-only results deliberately
	// have no data column, so restore this request's response for presentation.
	if immediateTerminal && task.PrivateData.ResultDiscarded {
		task.Data = result.TaskData
	}
	diagnostics.complete(task, result.Quota)

	return &taskSubmissionOutcome{Result: result, Task: task, RelayInfo: relayInfo}, nil
}

func presentTaskSubmission(c *gin.Context, outcome *taskSubmissionOutcome) {
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	// A native route that relayed the vendor's event stream has answered.
	if c.Writer.Written() {
		diagnostics.present(outcome.Task, "native_stream")
		return
	}
	if c.GetBool("native_task_adaptor") && outcome.Result.ClientResponse != nil {
		c.JSON(http.StatusOK, outcome.Result.ClientResponse)
		return
	}
	otherRatios := outcome.RelayInfo.PriceData.OtherRatios()
	if otherRatios == nil {
		otherRatios = map[string]float64{}
	}
	if ratiosJSON, err := common.Marshal(otherRatios); err == nil {
		c.Header("X-New-Api-Other-Ratios", string(ratiosJSON))
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedRoute); ok && pinned.Plugin != nil && pinned.Route.Render != "" {
			view, err := service.BuildTaskPluginView(outcome.Task)
			requestValue, _ := c.Get(pluginruntime.ContextKeyRouteRequest)
			requestContext, _ := requestValue.(pluginruntime.RouteRequestContext)
			if err == nil {
				viewValue, valueErr := taskPluginProtocolJSONValue(view)
				if valueErr == nil {
					if body, callErr := pinned.Plugin.Engine.CallPath(c.Request.Context(), "native", []string{pinned.Route.Render}, requestContext.JSValue(), viewValue); callErr == nil {
						if replyErr := middleware.WriteNativeReply(c, http.StatusOK, body); replyErr == nil {
							diagnostics.present(outcome.Task, "native_presenter")
							return
						} else {
							logger.LogError(c, common.LogText("task plugin native submit presenter failed: %s", replyErr.Error()))
						}
					} else {
						logger.LogError(c, common.LogText("task plugin native submit presenter failed: %s", callErr.Error()))
					}
				} else {
					logger.LogError(c, common.LogText("encode task plugin native submit view failed: %s", valueErr.Error()))
				}
			} else {
				logger.LogError(c, common.LogText("build task plugin native submit view failed: %s", err.Error()))
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == "openai_video" && pinned.Operation.Name == "create" {
			diagnostics.present(outcome.Task, "openai_video_create")
			c.JSON(http.StatusOK, outcome.Task.ToOpenAIVideo())
			return
		}
	}
	createdAt := outcome.Task.CreatedAt
	if createdAt == 0 {
		createdAt = outcome.Task.SubmitTime
	}
	diagnostics.present(outcome.Task, "host_fallback")
	c.JSON(http.StatusOK, map[string]any{
		"id":         outcome.Task.TaskID,
		"task_id":    outcome.Task.TaskID,
		"status":     "queued",
		"model":      outcome.RelayInfo.OriginModelName,
		"created_at": createdAt,
	})
}

func respondTaskSubmissionError(c *gin.Context, taskErr *taskdto.TaskError) {
	service.RecordRequestPolicyTermination(c, taskSubmissionAPIError(taskErr))
	newTaskPluginSubmitDiagnostics(c).presentError(taskErr)
	// The client of a relayed event stream already has the vendor's events,
	// including any error event; nothing can follow them.
	if c.Writer.Written() {
		return
	}
	if middleware.RespondTaskPluginError(c, publicTaskError(taskErr, common.PublicErrorSensitiveValues(c)...)) {
		return
	}
	respondTaskError(c, taskErr)
}

// respondTaskError writes the public task error projection.
func respondTaskError(c *gin.Context, taskErr *taskdto.TaskError) {
	publicError := publicTaskError(taskErr, common.PublicErrorSensitiveValues(c)...)
	if requestID := c.GetString(common.RequestIdKey); requestID != "" {
		publicError.Message = common.MessageWithRequestId(publicError.Message, requestID)
	}
	c.JSON(publicError.StatusCode, publicError)
}

// Public task errors retain redacted diagnostic messages while raw payloads
// and private provider identities remain internal.
func publicTaskError(taskErr *taskdto.TaskError, sensitiveValues ...string) *taskdto.TaskError {
	publicError := common.ClassifyPublicError(taskErr.Code, taskErr.Message, taskErr.StatusCode, taskErr.LocalError, sensitiveValues...)
	return &taskdto.TaskError{
		Code: publicError.Code, Message: publicError.Summary(), StatusCode: publicError.StatusCode,
		LocalError: true, NoRetry: taskErr.NoRetry,
	}
}

// taskSubmissionAPIError adapts a task error for the shared relay error paths.
// TaskError.Error is nil for many local rejections, so fall back to the message.
func taskSubmissionAPIError(taskErr *taskdto.TaskError) *types.NewAPIError {
	err := taskErr.Error
	if err == nil {
		err = errors.New(taskErr.Message)
	}
	return types.NewOpenAIError(err, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode)
}

// decideTaskRetry is the single retry decision for task submissions. The
// reason is recorded in the request policy decision events of the log details.
func decideTaskRetry(c *gin.Context, taskErr *taskdto.TaskError, retryTimes int) service.PolicyDecision {
	if service.MediaRetry(c) != nil && taskErr != nil {
		if taskErr.LocalError || taskErr.NoRetry || taskErr.StatusCode == http.StatusRequestTimeout || operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) || !c.GetBool("auto_switch_task_rejected") || c.Writer.Written() {
			return service.PolicyDecision{Action: "stop", Reason: "submission_unconfirmed", Source: "channel"}
		}
		return service.DecideMediaRetry(c, c.GetInt("channel_id"), taskErr.Code, taskErr.Message)
	}
	stop := service.PolicyDecision{Action: "stop", Source: "system"}
	retry := service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}
	bridgeBlocksRetry := false
	bridge := c.GetString("transfer_execution_id") != ""
	if taskErr != nil && bridge {
		// This host-generated code is emitted only after reading a non-2xx
		// response completely. Local, transport and parse failures cannot qualify.
		bridgeBlocksRetry = taskErr.LocalError || taskErr.Code != "fail_to_fetch_task" ||
			taskErr.StatusCode < 400 || taskErr.StatusCode > 599 ||
			taskErr.StatusCode == http.StatusForbidden || taskErr.StatusCode == http.StatusRequestTimeout ||
			operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode)
	}
	switch {
	case taskErr == nil:
		stop.Reason = "request_completed"
	case bridgeBlocksRetry:
		stop.Reason = "transfer_dispatch_once"
	case taskErr.NoRetry:
		stop.Reason = "task_accepted"
	case taskErr.LocalError:
		stop.Reason = "local_rejection"
	case common.ShouldStopRetryForSafety(taskErr.Code, taskErr.Message):
		stop.Reason = "safety_related_error"
	case service.AutoSwitchAttempt(c) != nil && c.GetBool("auto_switch_task_dispatched") && !c.GetBool("auto_switch_task_rejected"):
		stop.Reason = "submission_unconfirmed"
	case service.ShouldSkipRetryAfterChannelAffinityFailure(c):
		stop.Reason, stop.Source = "strict_session", "session_rule"
		if source := service.RequestPolicy(c).SessionModeSource; source != "" {
			stop.Source = source
		}
	case retryTimes <= 0:
		stop.Reason, stop.Source = "attempt_budget_exhausted", "global"
	case service.GetChannelConstraints(c).SuppressesRetry():
		stop.Reason, stop.Source = "pinned_channel", "channel_constraint"
	case bridge:
		if operation_setting.ShouldRetryByStatusCode(taskErr.StatusCode) {
			retry.Source = "global"
			return retry
		}
		stop.Reason, stop.Source = "status_not_retryable", "global"
	case taskErr.StatusCode == http.StatusTooManyRequests, taskErr.StatusCode == 307:
		return retry
	case taskErr.StatusCode/100 == 5:
		// 超时不重试
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			stop.Reason = "system_retry_exclusion"
			break
		}
		return retry
	case taskErr.StatusCode == http.StatusBadRequest, taskErr.StatusCode == 408:
		// azure处理超时不重试
		stop.Reason = "status_not_retryable"
	case taskErr.StatusCode/100 == 2:
		stop.Reason = "system_retry_exclusion"
	default:
		return retry
	}
	return stop
}
