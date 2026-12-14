package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	asyncImageWorkerContextKey      = "async_image_worker"
	suppressRelayErrorLogContextKey = "suppress_relay_error_log"
)

var internalAsyncImageWorkerSerial atomic.Int64
var internalAsyncImageWorkerGeneration atomic.Int64
var internalAsyncImageTimeoutSweepAt atomic.Int64

type internalAsyncChannelRetryDetail = model.AsyncImageRetryDetail

func StartInternalAsyncImageWorkerLoop() {
	common.SysLog(fmt.Sprintf("internal async image worker supervisor started: workers=%d max_unfinished=%d", common.GetAsyncImageWorkerConcurrency(), common.GetAsyncImageMaxUnfinishedTasks()))
	go superviseInternalAsyncImageWorkers()
}

func superviseInternalAsyncImageWorkers() {
	currentWorkers := -1
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		targetWorkers := common.GetAsyncImageWorkerConcurrency()
		if targetWorkers != currentWorkers {
			generation := internalAsyncImageWorkerGeneration.Add(1)
			currentWorkers = targetWorkers
			common.SysLog(fmt.Sprintf("internal async image worker target updated: workers=%d max_unfinished=%d", targetWorkers, common.GetAsyncImageMaxUnfinishedTasks()))
			for slot := 0; slot < targetWorkers; slot++ {
				workerID := int(internalAsyncImageWorkerSerial.Add(1))
				go runInternalAsyncImageWorker(workerID, slot, generation)
			}
		}
		<-ticker.C
	}
}

func runInternalAsyncImageWorker(workerID int, slot int, generation int64) {
	for {
		if internalAsyncImageWorkerGeneration.Load() != generation {
			return
		}
		if slot >= common.GetAsyncImageWorkerConcurrency() {
			return
		}
		runInternalAsyncImageWorkerOnce(workerID)
		time.Sleep(2 * time.Second)
	}
}

func runInternalAsyncImageWorkerOnce(workerID int) {
	sweepTimedOutInternalAsyncImageTasks(context.Background())
	staleBefore := time.Now().Unix() - int64(common.GetAsyncImageWorkerStaleMinutes()*60)
	tasks := model.GetRunnableInternalAsyncImageTasks(1, staleBefore)
	if len(tasks) == 0 {
		return
	}
	for _, task := range tasks {
		if task == nil {
			continue
		}
		if !claimInternalAsyncImageTask(task) {
			continue
		}
		ctx := context.Background()
		cancel := func() {}
		if timeoutSeconds := common.GetAsyncImageTaskTimeoutSeconds(); timeoutSeconds > 0 {
			if state := task.PrivateData.MediaRetry; state != nil {
				deadline := time.Unix(state.ExecutionTimeoutStart(task.StartTime)+int64(timeoutSeconds), 0)
				ctx, cancel = context.WithDeadline(ctx, deadline)
			} else {
				ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
			}
		}
		if err := executeInternalAsyncImageTask(ctx, task); err != nil {
			logger.LogError(context.Background(), fmt.Sprintf("internal async image worker %d task %s failed: %s", workerID, task.TaskID, err.Error()))
		}
		cancel()
	}
}

func sweepTimedOutInternalAsyncImageTasks(ctx context.Context) {
	now := time.Now().Unix()
	lastSweepAt := internalAsyncImageTimeoutSweepAt.Load()
	if now-lastSweepAt < 15 {
		return
	}
	if !internalAsyncImageTimeoutSweepAt.CompareAndSwap(lastSweepAt, now) {
		return
	}
	timeoutSeconds := common.GetAsyncImageTaskTimeoutSeconds()
	if timeoutSeconds <= 0 {
		return
	}
	cutoff := now - int64(timeoutSeconds)
	tasks := model.GetTimedOutInternalAsyncImageTasks(cutoff, 100)
	if len(tasks) == 0 {
		return
	}
	for _, task := range tasks {
		if task == nil || !task.PrivateData.InternalAsync {
			continue
		}
		totalSeconds := int64(timeoutSeconds) + task.PrivateData.MediaRetry.ExecutionTimeoutStart(task.StartTime) - task.StartTime
		reason := fmt.Sprintf("async image task timed out after %d seconds", totalSeconds)
		failInternalAsyncImageTask(ctx, task, reason)
	}
}

func claimInternalAsyncImageTask(task *model.Task) bool {
	oldStatus := task.Status
	now := time.Now().Unix()
	task.Status = model.TaskStatusInProgress
	task.Progress = "50%"
	if task.StartTime == 0 {
		task.StartTime = now
	}
	task.PrivateData.WorkerAttempts++
	task.PrivateData.WorkerHeartbeatAt = now
	won, err := task.UpdateInternalAsyncImageTask(oldStatus, task.PrivateData.WorkerAttempts-1)
	if err != nil {
		logger.LogError(context.Background(), fmt.Sprintf("claim internal async image task %s failed: %s", task.TaskID, err.Error()))
		return false
	}
	return won
}

func executeInternalAsyncImageTask(ctx context.Context, task *model.Task) error {
	ctx, finishDelivery := service.TrackAsyncImageDelivery(ctx, task.TaskID, task.PrivateData.WorkerAttempts)
	defer finishDelivery()
	imageResponseBody, channelID, proxy, usage, err := runInternalAsyncImageRelay(ctx, task)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			totalSeconds := int64(common.GetAsyncImageTaskTimeoutSeconds()) + task.PrivateData.MediaRetry.ExecutionTimeoutStart(task.StartTime) - task.StartTime
			err = fmt.Errorf("async image task timed out after %d seconds", totalSeconds)
		}
		failInternalAsyncImageTask(ctx, task, err.Error())
		return err
	}

	imageResp, err := parseInternalAsyncImageResponse(task, imageResponseBody)
	if err != nil {
		service.RecordAutoSwitchTaskFailure(ctx, task, 0, "", "image_result_unavailable")
		failInternalAsyncImageTask(ctx, task, "parse image response failed: "+err.Error())
		return err
	}
	if err = service.StoreAsyncImageResults(task, proxy, imageResp); err != nil {
		service.RecordAutoSwitchTaskFailure(ctx, task, 0, "", "image_result_unavailable")
		failInternalAsyncImageTask(ctx, task, "store async image result failed: "+err.Error())
		return err
	}
	// An unavailable CDN affects channel health, independently of billing for
	// a completed generation and recovery of its original result.
	deferred := slices.ContainsFunc(task.PrivateData.ImageAssets, func(asset model.AsyncImageAsset) bool { return asset.DeferredDownload })
	if deferred {
		service.RecordAutoSwitchTaskFailure(ctx, task, 0, "", "image_result_unavailable")
	} else {
		service.RecordAutoSwitchTaskResult(ctx, task, &relaycommon.TaskInfo{Status: model.TaskStatusSuccess})
	}

	now := time.Now().Unix()
	task.ChannelId = channelID
	task.Progress = "100%"
	task.FailReason = ""
	if task.StartTime == 0 {
		task.StartTime = now
	}
	task.FinishTime = now
	task.Data = service.BuildStoredAsyncImageResultsData(task, imageResp.Created)

	preSettlementQuota := task.Quota
	var quotaClamp *common.QuotaClamp
	if task.PrivateData.RequestRelayFormat == relay.PluginAsyncImageFormat {
		if err := service.AdjustTaskQuotaForFinalSettlement(ctx, task, task.PrivateData.ActualQuota, "plugin image usage settlement"); err != nil {
			return fmt.Errorf("plugin image usage settlement failed: %w", err)
		}
	}
	if usage == nil && task.PrivateData.RequestRelayFormat == relay.NativeAsyncImageFormat {
		// All native task paths (including durable resume and channel retry)
		// return the completed envelope instead of going through DoResponse.
		if raw := gjson.GetBytes(imageResponseBody, "usage"); raw.IsObject() {
			var reported dto.Usage
			if err := common.Unmarshal([]byte(raw.Raw), &reported); err != nil {
				logger.LogWarn(ctx, fmt.Sprintf("async image task %s returned invalid usage; keeping reserved quota", task.TaskID))
			} else {
				service.NormalizeOpenAIImageUsage(&reported)
				if service.ValidUsage(&reported) {
					usage = &reported
				}
			}
		}
	}
	if retry := task.PrivateData.ImageRetry; retry != nil && retry.SettlementQuota != nil && task.PrivateData.RequestRelayFormat != relay.PluginAsyncImageFormat {
		if bc := task.PrivateData.BillingContext; usage == nil || bc != nil && bc.PerCallBilling {
			if err := service.AdjustTaskQuotaForFinalSettlement(ctx, task, *retry.SettlementQuota, "ordinary image replacement settlement"); err != nil {
				return fmt.Errorf("async image replacement settlement failed: %w", err)
			}
		}
	}
	if usage != nil {
		task.PrivateData.PromptTokens = usage.PromptTokens
		task.PrivateData.CompletionTokens = usage.CompletionTokens
		task.PrivateData.TotalTokens = usage.TotalTokens
		task.PrivateData.UsageDetails = service.BuildTaskUsageDetails(usage)
		// A provider reporting tokens does not change a per-call price.
		if bc := task.PrivateData.BillingContext; bc == nil || !bc.PerCallBilling {
			var actualQuota int
			tiered := false
			if bc != nil && bc.TieredSnapshot != nil && !bc.TieredSnapshot.TaskUsageBilling && task.PrivateData.RequestRelayFormat != relay.PluginAsyncImageFormat {
				info := &relaycommon.RelayInfo{}
				prepareInternalAsyncRelayInfo(task, info)
				if retry := task.PrivateData.ImageRetry; retry != nil {
					info.BillingRequestInput = retry.SettlementInput
				}
				if path := task.PrivateData.ImageBillingInputPath; path != "" {
					info.BillingRequestInput, err = relay.ReadImageBillingInput(path)
					if err != nil {
						return fmt.Errorf("read image billing input: %w", err)
					}
				}
				snap := bc.TieredSnapshot
				params := service.BuildTieredTokenParams(usage, usage.UsageSemantic == "anthropic", billingexpr.UsedVarsByHash(snap.ExprString, snap.ExprHash))
				var result *billingexpr.TieredResult
				tiered, actualQuota, result = service.TryTieredSettle(info, params)
				quotaClamp = info.QuotaClamp
				if result != nil {
					snap.EstimatedTier = result.MatchedTier
				}
			}
			if !tiered {
				actualQuota, quotaClamp = service.CalculateTaskQuotaByUsageChecked(task, usage)
			}
			if !tiered && actualQuota <= 0 && bc != nil && bc.ImageTokenFallbackQuota != nil {
				actualQuota = *bc.ImageTokenFallbackQuota
			}
			if tiered || actualQuota > 0 || bc != nil && bc.ImageTokenFallbackQuota != nil {
				if err = service.AdjustTaskQuotaForFinalSettlement(ctx, task, actualQuota, "async image usage settlement"); err != nil {
					return fmt.Errorf("async image usage settlement failed: %w", err)
				}
			}
		}
	}
	if usage == nil && task.PrivateData.RequestRelayFormat != relay.PluginAsyncImageFormat {
		if bc := task.PrivateData.BillingContext; bc != nil && bc.ImageTokenFallbackQuota != nil {
			if err = service.AdjustTaskQuotaForFinalSettlement(ctx, task, *bc.ImageTokenFallbackQuota, "image usage missing; exclude reservation floor"); err != nil {
				return fmt.Errorf("async image fallback settlement failed: %w", err)
			}
		}
	}

	task.Status = model.TaskStatusSuccess
	retainedInput := service.CaptureImageTaskInput(task)
	snapshotPath := clearInternalAsyncImageRequestSnapshotFields(task)
	won, updateErr := task.UpdateInternalAsyncImageTask(model.TaskStatusInProgress, task.PrivateData.WorkerAttempts)
	if updateErr != nil || !won {
		if task.Quota != preSettlementQuota {
			if rollbackErr := service.AdjustTaskQuotaForFinalSettlement(ctx, task, preSettlementQuota, "rollback after task status transition failure"); rollbackErr != nil {
				logger.LogError(ctx, fmt.Sprintf("internal async image task %s billing rollback failed: %s", task.TaskID, rollbackErr.Error()))
			}
		}
		if updateErr != nil {
			return updateErr
		}
		logger.LogWarn(ctx, fmt.Sprintf("internal async image task %s already transitioned, skip settle", task.TaskID))
		return nil
	}
	if err := service.RetainImageTaskInput(retainedInput); err != nil {
		logger.LogError(ctx, fmt.Sprintf("retain image task input for %s: %s", task.TaskID, err))
	}
	removeInternalAsyncImageRequestSnapshot(snapshotPath...)
	if err = service.ConfirmTaskBillingSettled(ctx, task, task.Quota, "async image stored", quotaClamp); err != nil {
		return fmt.Errorf("confirm async image billing failed: %w", err)
	}
	return nil
}

func runInternalAsyncImageRelay(ctx context.Context, task *model.Task) ([]byte, int, string, *dto.Usage, error) {
	if task.PrivateData.ImageRetry != nil {
		return runRetryableAsyncImageRelay(ctx, task)
	}
	if task.PrivateData.RequestRelayFormat == relay.PluginAsyncImageFormat {
		body, proxy, err := runQueuedTaskPluginImage(ctx, task)
		return body, task.ChannelId, proxy, nil, err
	}
	if task.PrivateData.RequestRelayFormat == relay.NativeAsyncImageFormat {
		body, channelID, proxy, err := relay.ResumeNativeAsyncImageTask(ctx, task)
		var failure *relay.NativeImageTaskError
		if errors.As(err, &failure) {
			service.RecordAutoSwitchTaskFailure(ctx, task, failure.StatusCode, failure.Code+" "+failure.Type, failure.Message)
		} else if errors.Is(err, relay.ErrNativeImageResultUnavailable) {
			service.RecordAutoSwitchTaskFailure(ctx, task, 0, "", "image_result_unavailable")
		}
		return body, channelID, proxy, nil, err
	}
	body, err := os.ReadFile(task.PrivateData.RequestBodyPath)
	if err != nil {
		return nil, 0, "", nil, fmt.Errorf("read request snapshot failed: %w", err)
	}

	var lastErr *types.NewAPIError
	var lastChannel *model.Channel
	var lastCtx *gin.Context
	var lastProxy string

	retryPath := make([]string, 0, common.RetryTimes+1)
	retryDetails := make([]internalAsyncChannelRetryDetail, 0, common.RetryTimes+1)
	retryParam := &service.RetryParam{
		Ctx:        nil,
		TokenGroup: task.Group,
		ModelName:  task.Properties.OriginModelName,
		Retry:      common.GetPointer(0),
	}

	for ; retryParam.GetRetry() <= common.RetryTimes; retryParam.IncreaseRetry() {
		attemptStartedAtMS := time.Now().UnixMilli()
		c, recorder, channel, newAPIError, err := runInternalAsyncImageRelayOnce(ctx, task, body, retryParam)
		finishedAt := time.Now()
		if err != nil {
			return nil, 0, "", nil, err
		}
		var lastUsage *dto.Usage
		if c != nil {
			defer service.ReleaseAutoSwitchAttempt(c)
			lastCtx = c
			if usageValue, ok := c.Get("async_image_usage"); ok {
				if usage, ok := usageValue.(*dto.Usage); ok {
					lastUsage = usage
				}
			}
		}
		if channel != nil {
			lastChannel = channel
			lastProxy = channel.GetSetting().Proxy
			retryPath = append(retryPath, fmt.Sprintf("%d", channel.Id))
			persistInternalAsyncChannelRetryPath(task, retryPath)
		}
		if newAPIError == nil {
			if channel == nil {
				return nil, 0, "", nil, fmt.Errorf("internal async image relay selected no channel")
			}
			setInternalAsyncChannelRetryPath(task, retryPath)
			task.PrivateData.AutoSwitch = service.AutoSwitchAttempt(c)
			service.DetachAutoSwitchAttempt(c)
			if value, ok := c.Get(relay.NativeAsyncImageFormat); ok {
				snapshot, ok := value.(*relay.NativeAsyncImageSnapshot)
				if !ok {
					return nil, channel.Id, lastProxy, nil, fmt.Errorf("invalid native image snapshot")
				}
				oldPath := task.PrivateData.RequestBodyPath
				if err := relay.SaveNativeAsyncImageSnapshot(task, snapshot); err != nil {
					return nil, channel.Id, lastProxy, nil, err
				}
				if err := model.UpdateTaskPrivateData(task.ID, task.PrivateData); err != nil {
					return nil, channel.Id, lastProxy, nil, err
				}
				removeInternalAsyncImageRequestSnapshot(oldPath)
				body, channelID, proxy, err := relay.ResumeNativeAsyncImageTask(ctx, task)
				var failure *relay.NativeImageTaskError
				if errors.As(err, &failure) {
					service.RecordAutoSwitchTaskFailure(ctx, task, failure.StatusCode, failure.Code+" "+failure.Type, failure.Message)
				} else if errors.Is(err, relay.ErrNativeImageResultUnavailable) {
					service.RecordAutoSwitchTaskFailure(ctx, task, 0, "", "image_result_unavailable")
				}
				return body, channelID, proxy, nil, err
			}
			return recorder.Body.Bytes(), channel.Id, lastProxy, lastUsage, nil
		}
		lastErr = service.NormalizeViolationFeeError(newAPIError)
		service.RecordAutoSwitchRequestResult(c, false, lastErr)
		retryDetails = append(retryDetails, buildInternalAsyncChannelRetryDetail(retryParam.GetRetry()+1, channel, lastErr, attemptStartedAtMS, finishedAt))
		if channel != nil {
			c.Set(suppressRelayErrorLogContextKey, true)
			c.Set("async_channel_retry_path", append([]string(nil), retryPath...))
			processChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), lastErr, nil)
		}
		if !shouldRetry(c, lastErr, common.RetryTimes-retryParam.GetRetry()) {
			break
		}
	}
	setInternalAsyncChannelRetryPath(task, retryPath)

	if lastErr != nil {
		recordInternalAsyncImageFinalErrorLog(lastCtx, task, lastChannel, lastErr, retryPath, retryDetails)
		if lastChannel != nil {
			return nil, lastChannel.Id, lastProxy, nil, lastErr
		}
		return nil, 0, "", nil, lastErr
	}
	return nil, 0, "", nil, fmt.Errorf("internal async image relay failed")
}

func runInternalAsyncImageRelayOnce(ctx context.Context, task *model.Task, body []byte, retryParam *service.RetryParam) (*gin.Context, *httptest.ResponseRecorder, *model.Channel, *types.NewAPIError, error) {
	if isCompatibleImageFormat(task.PrivateData.RequestRelayFormat) {
		return runInternalAsyncCompatibleImageRelayOnce(ctx, task, body, retryParam)
	}
	if task.PrivateData.RequestRelayFormat == string(types.RelayFormatGemini) || task.Action == constant.TaskActionGeminiImage {
		return runInternalAsyncGeminiImageRelayOnce(ctx, task, body, retryParam)
	}
	return runInternalAsyncOpenAIImageRelayOnce(ctx, task, body, retryParam)
}

func runInternalAsyncOpenAIImageRelayOnce(ctx context.Context, task *model.Task, body []byte, retryParam *service.RetryParam) (*gin.Context, *httptest.ResponseRecorder, *model.Channel, *types.NewAPIError, error) {
	c, recorder, imageReq, relayInfo, err := buildInternalAsyncImageContext(ctx, task, body)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	retryParam.Ctx = c
	channel, channelErr := getChannel(c, relayInfo, retryParam)
	if channelErr != nil {
		return c, recorder, channel, channelErr, nil
	}
	addUsedChannel(c, channel.Id)
	c.Request = c.Request.WithContext(service.BeginUpstreamDelivery(c.Request.Context(), channel.Id, retryParam.GetRetry()+1))
	relayInfo.Request = imageReq
	return c, recorder, channel, relay.ImageHelper(c, relayInfo), nil
}

func runInternalAsyncGeminiImageRelayOnce(ctx context.Context, task *model.Task, body []byte, retryParam *service.RetryParam) (*gin.Context, *httptest.ResponseRecorder, *model.Channel, *types.NewAPIError, error) {
	c, recorder, geminiReq, relayInfo, err := buildInternalAsyncGeminiImageContext(ctx, task, body)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	retryParam.Ctx = c
	channel, channelErr := getChannel(c, relayInfo, retryParam)
	if channelErr != nil {
		return c, recorder, channel, channelErr, nil
	}
	addUsedChannel(c, channel.Id)
	c.Request = c.Request.WithContext(service.BeginUpstreamDelivery(c.Request.Context(), channel.Id, retryParam.GetRetry()+1))
	relayInfo.Request = geminiReq
	return c, recorder, channel, geminiRelayHandler(c, relayInfo), nil
}

func channelAttemptElapsedMS(startedAtMS int64, finishedAt time.Time) *int64 {
	if startedAtMS <= 0 || startedAtMS > finishedAt.UnixMilli() {
		return nil
	}
	return common.GetPointer(finishedAt.UnixMilli() - startedAtMS)
}

func buildInternalAsyncChannelRetryDetail(attempt int, channel *model.Channel, err *types.NewAPIError, startedAtMS int64, finishedAt time.Time) internalAsyncChannelRetryDetail {
	detail := internalAsyncChannelRetryDetail{
		Attempt:     attempt,
		Status:      "error",
		AttemptedAt: finishedAt.Unix(),
	}
	if channel != nil {
		detail.ElapsedMS = channelAttemptElapsedMS(startedAtMS, finishedAt)
		detail.ChannelID = channel.Id
		detail.ChannelName = channel.Name
		detail.ChannelType = channel.Type
	}
	if err != nil {
		detail.StatusCode = err.StatusCode
		detail.ErrorType = string(err.GetErrorType())
		detail.ErrorCode = string(err.GetErrorCode())
		detail.Error = err.MaskSensitiveErrorWithStatusCode()
	}
	return detail
}

func buildInternalAsyncImageContext(ctx context.Context, task *model.Task, body []byte) (*gin.Context, *httptest.ResponseRecorder, *dto.ImageRequest, *relaycommon.RelayInfo, error) {
	c, recorder, err := buildInternalAsyncBaseContext(ctx, task, body)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	relayMode := relayconstant.RelayModeImagesGenerations
	if c.Request.URL.Path == "/v1/images/edits" || task.Action == constant.TaskActionImageEdit {
		relayMode = relayconstant.RelayModeImagesEdits
	}
	c.Set("relay_mode", relayMode)
	imageReq, err := helper.GetAndValidOpenAIImageRequest(c, relayMode)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	service.AppendImageRequestFilter(c)
	if task.Properties.OriginModelName == "" {
		task.Properties.OriginModelName = imageReq.Model
		common.SetContextKey(c, constant.ContextKeyOriginalModel, imageReq.Model)
	}
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatOpenAIImage, imageReq, nil)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	prepareInternalAsyncRelayInfo(task, relayInfo)
	return c, recorder, imageReq, relayInfo, nil
}

func buildInternalAsyncGeminiImageContext(ctx context.Context, task *model.Task, body []byte) (*gin.Context, *httptest.ResponseRecorder, *dto.GeminiChatRequest, *relaycommon.RelayInfo, error) {
	c, recorder, err := buildInternalAsyncBaseContext(ctx, task, body)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	c.Set("relay_mode", relayconstant.RelayModeGemini)
	geminiReq, err := helper.GetAndValidateGeminiRequest(c)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatGemini, geminiReq, nil)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	prepareInternalAsyncRelayInfo(task, relayInfo)
	return c, recorder, geminiReq, relayInfo, nil
}

func buildInternalAsyncBaseContext(ctx context.Context, task *model.Task, body []byte) (*gin.Context, *httptest.ResponseRecorder, error) {
	// Queue time and prior attempts may outlive the signed URL in the saved
	// request. Refresh from this task owner's retained bytes on every attempt.
	body, contentType, err := service.RefreshTaskReferenceBody(task, body)
	if err != nil {
		return nil, nil, fmt.Errorf("refresh image references before submission: %w", err)
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	method := task.PrivateData.RequestMethod
	if method == "" {
		method = http.MethodPost
	}
	path := task.PrivateData.RequestPath
	if path == "" {
		if task.Action == constant.TaskActionImageEdit {
			path = "/v1/images/edits"
		} else {
			path = "/v1/images/generations"
		}
	}
	target := path
	if task.PrivateData.RequestQuery != "" {
		target += "?" + task.PrivateData.RequestQuery
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.ContentLength = int64(len(body))
	c.Request = req
	c.Set(common.KeyRequestBody, body)
	if task.PrivateData.TransferExecutionID != "" {
		c.Set("transfer_execution_id", task.PrivateData.TransferExecutionID)
	}
	c.Set("async_image_worker", true)
	c.Set(asyncImageWorkerContextKey, true)
	c.Set(suppressRelayErrorLogContextKey, true)
	c.Set("id", task.UserId)
	c.Set("token_id", task.PrivateData.TokenId)
	c.Set("group", task.Group)
	c.Set("user_group", task.Group)
	common.SetContextKey(c, constant.ContextKeyUserId, task.UserId)
	common.SetContextKey(c, constant.ContextKeyTokenId, task.PrivateData.TokenId)
	common.SetContextKey(c, constant.ContextKeyTokenKey, "async-image-worker")
	common.SetContextKey(c, constant.ContextKeyUsingGroup, task.Group)
	common.SetContextKey(c, constant.ContextKeyUserGroup, task.Group)
	common.SetContextKey(c, constant.ContextKeyTokenGroup, task.Group)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, task.Properties.OriginModelName)
	common.SetContextKey(c, constant.ContextKeyRequestStartTime, time.Now())
	c.Set(common.RequestIdKey, task.TaskID)
	setInternalAsyncIdentity(c, task)
	return c, recorder, nil
}

func recordInternalAsyncImageFinalErrorLog(c *gin.Context, task *model.Task, channel *model.Channel, err *types.NewAPIError, retryPath []string, retryDetails []internalAsyncChannelRetryDetail) {
	if c == nil || task == nil || err == nil || !constant.ErrorLogEnabled || !types.IsRecordErrorLog(err) {
		return
	}
	path := append([]string(nil), retryPath...)
	content := internalAsyncImageFinalErrorContent(err, path)
	channelID := 0
	channelName := ""
	channelType := 0
	if channel != nil {
		channelID = channel.Id
		channelName = channel.Name
		channelType = channel.Type
	}
	modelName := task.Properties.OriginModelName
	if modelName == "" && task.PrivateData.BillingContext != nil {
		modelName = task.PrivateData.BillingContext.OriginModelName
	}
	other := model.NewLogOther()
	other.SetPublic("error_type", err.GetErrorType())
	other.SetPublic("error_code", err.GetErrorCode())
	other.SetPublic("status_code", err.StatusCode)
	other.SetPublic("is_task", true)
	other.SetPublic("async_task", true)
	other.SetPublic("task_id", task.TaskID)
	other.SetAdmin("upstream_delivery", service.AsyncImageDeliverySnapshot(task.TaskID, task.PrivateData.WorkerAttempts))
	other.SetAdmin("channel_id", channelID)
	other.SetAdmin("channel_name", channelName)
	other.SetAdmin("channel_type", channelType)
	other.SetAdmin("use_channel", path)
	other.SetAdmin("async_channel_retry_path", path)
	if len(retryDetails) > 0 {
		other.SetAdmin("async_channel_retry_details", retryDetails)
	}

	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	} else if task.PrivateData.RequestPath != "" {
		other.SetPublic("request_path", task.PrivateData.RequestPath)
	}
	c.Set(common.RequestIdKey, task.TaskID)
	c.Set("id", task.UserId)
	c.Set("token_id", task.PrivateData.TokenId)
	c.Set("group", task.Group)
	if channelID > 0 {
		c.Set("channel_id", channelID)
		c.Set("channel_name", channelName)
		c.Set("channel_type", channelType)
	}
	useTimeSeconds := internalAsyncImageFinalErrorUseTime(task, c)
	model.RecordErrorLog(c, task.UserId, channelID, modelName, c.GetString("token_name"), content, task.PrivateData.TokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), task.Group, other)
}

func internalAsyncImageFinalErrorContent(err *types.NewAPIError, retryPath []string) string {
	content := err.MaskSensitiveErrorWithStatusCode()
	if len(retryPath) == 0 {
		return content
	}
	return fmt.Sprintf("%s; retry: %s", content, strings.Join(retryPath, " -> "))
}

func internalAsyncImageFinalErrorUseTime(task *model.Task, c *gin.Context) int {
	now := time.Now()
	if task != nil && task.StartTime > 0 {
		elapsed := now.Unix() - task.StartTime
		if elapsed > 0 {
			return int(elapsed)
		}
		return 0
	}
	startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
	if startTime.IsZero() {
		return 0
	}
	elapsed := int(now.Sub(startTime).Seconds())
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

func setInternalAsyncIdentity(c *gin.Context, task *model.Task) {
	if c == nil || task == nil {
		return
	}
	if task.UserId > 0 {
		if username, err := model.GetUsernameById(task.UserId, false); err == nil && username != "" {
			c.Set("username", username)
		}
	}
	if task.PrivateData.TokenId > 0 {
		if token, err := model.GetTokenById(task.PrivateData.TokenId); err == nil && token != nil && token.Name != "" {
			c.Set("token_name", token.Name)
		}
	}
}

func setInternalAsyncChannelRetryPath(task *model.Task, retryPath []string) {
	if task == nil || len(retryPath) == 0 {
		return
	}
	task.PrivateData.ChannelRetryPath = append([]string(nil), retryPath...)
}

func persistInternalAsyncChannelRetryPath(task *model.Task, retryPath []string) {
	setInternalAsyncChannelRetryPath(task, retryPath)
	if task == nil || task.ID == 0 || len(retryPath) == 0 {
		return
	}
	if err := model.UpdateTaskPrivateData(task.ID, task.PrivateData); err != nil {
		logger.LogError(context.Background(), fmt.Sprintf("persist internal async image task %s retry path failed: %s", task.TaskID, err.Error()))
	}
}

func prepareInternalAsyncRelayInfo(task *model.Task, relayInfo *relaycommon.RelayInfo) {
	relayInfo.ChannelMeta = &relaycommon.ChannelMeta{}
	relayInfo.PriceData.ReplaceOtherRatios(nil)
	if bc := task.PrivateData.BillingContext; bc != nil {
		relayInfo.PriceData.ModelPrice = bc.ModelPrice
		relayInfo.PriceData.GroupRatioInfo.GroupRatio = bc.GroupRatio
		relayInfo.PriceData.ModelRatio = bc.ModelRatio
		relayInfo.PriceData.UsePrice = bc.PerCallBilling
		relayInfo.TieredBillingSnapshot = bc.TieredSnapshot
		relayInfo.ImageTokenFallbackQuota = bc.ImageTokenFallbackQuota
		relayInfo.ImageTokenReserveUSD = bc.ImageTokenReserveUSD
		relayInfo.PriceData.ReplaceOtherRatios(bc.OtherRatios)
		if bc.GroupRatio > 0 {
			estimate := task.Quota
			if bc.ImageTokenFallbackQuota != nil {
				estimate = *bc.ImageTokenFallbackQuota
			}
			relayInfo.ImageQuotaBeforeGroup = float64(estimate) / bc.GroupRatio
		}
	}
	relayInfo.FinalPreConsumedQuota = task.Quota
	relayInfo.PriceData.Quota = task.Quota
	relayInfo.PriceData.QuotaToPreConsume = task.Quota
}

func parseInternalAsyncImageResponse(task *model.Task, body []byte) (dto.ImageResponse, error) {
	if task != nil && isCompatibleImageFormat(task.PrivateData.RequestRelayFormat) {
		return compatibleImageResponse(body)
	}
	if task != nil && (task.PrivateData.RequestRelayFormat == string(types.RelayFormatGemini) || task.Action == constant.TaskActionGeminiImage) {
		return geminiImageResponseToOpenAIImageResponse(body)
	}
	var imageResp dto.ImageResponse
	err := common.Unmarshal(body, &imageResp)
	return imageResp, err
}

func geminiImageResponseToOpenAIImageResponse(body []byte) (dto.ImageResponse, error) {
	var geminiResp dto.GeminiChatResponse
	if err := common.Unmarshal(body, &geminiResp); err != nil {
		return dto.ImageResponse{}, err
	}
	imageResp := dto.ImageResponse{
		Created: common.GetTimestamp(),
		Data:    make([]dto.ImageData, 0, 1),
	}
	for _, candidate := range geminiResp.Candidates {
		start := len(imageResp.Data)
		for _, part := range candidate.Content.Parts {
			if part.Thought {
				continue
			}
			if inline := part.InlineData; inline != nil && strings.HasPrefix(strings.ToLower(inline.MimeType), "image/") && strings.TrimSpace(inline.Data) != "" {
				imageResp.Data = append(imageResp.Data, dto.ImageData{B64Json: fmt.Sprintf("data:%s;base64,%s", inline.MimeType, inline.Data)})
			} else if source := service.GeminiImageFileURL(&part); source != "" {
				imageResp.Data = append(imageResp.Data, dto.ImageData{Url: source})
			}
		}
		// Some Gemini-compatible providers put the result in Markdown instead
		// of a media part. Prefer the candidate's native images when present.
		if len(imageResp.Data) > start {
			continue
		}
		for _, part := range candidate.Content.Parts {
			if part.Thought || part.Text == "" {
				continue
			}
			for _, match := range markdownImage.FindAllStringSubmatch(part.Text, -1) {
				source := match[1]
				mediaType, payload, ok := strings.Cut(source, ";base64,")
				if ok && strings.HasPrefix(mediaType, "data:image/") && len(mediaType) > len("data:image/") && payload != "" {
					imageResp.Data = append(imageResp.Data, dto.ImageData{B64Json: source})
				}
			}
		}
	}
	if len(imageResp.Data) == 0 {
		return imageResp, fmt.Errorf("gemini response returned no image result")
	}
	return imageResp, nil
}

func failInternalAsyncImageTask(ctx context.Context, task *model.Task, reason string) {
	now := time.Now().Unix()
	task.Status = model.TaskStatusFailure
	task.Progress = "100%"
	task.FailReason = formatInternalAsyncFailureReason(task, reason)
	if task.StartTime == 0 {
		task.StartTime = now
	}
	task.FinishTime = now
	task.Data = service.BuildFailedAsyncImageTaskData(task)
	retainedInput := service.CaptureImageTaskInput(task)
	snapshotPath := clearInternalAsyncImageRequestSnapshotFields(task)
	won, err := task.UpdateInternalAsyncImageTask(model.TaskStatusInProgress, task.PrivateData.WorkerAttempts)
	if err != nil {
		logger.LogError(ctx, fmt.Sprintf("fail internal async image task %s update failed: %s", task.TaskID, err.Error()))
		return
	}
	if !won {
		logger.LogWarn(ctx, fmt.Sprintf("internal async image task %s already transitioned, skip refund", task.TaskID))
		return
	}
	if err := service.RetainImageTaskInput(retainedInput); err != nil {
		logger.LogError(ctx, fmt.Sprintf("retain image task input for %s: %s", task.TaskID, err))
	}
	removeInternalAsyncImageRequestSnapshot(snapshotPath...)
	if err := service.RefundTaskQuota(ctx, task, reason); err != nil {
		logger.LogError(ctx, fmt.Sprintf("refund internal async image task %s failed: %s", task.TaskID, err.Error()))
	}
}

func formatInternalAsyncFailureReason(task *model.Task, reason string) string {
	if task == nil || len(task.PrivateData.ChannelRetryPath) == 0 {
		return reason
	}
	if strings.Contains(reason, "Async Channel Retry Path:") {
		return reason
	}
	return fmt.Sprintf("%s\nAsync Channel Retry Path: %s", reason, strings.Join(task.PrivateData.ChannelRetryPath, " -> "))
}

func clearInternalAsyncImageRequestSnapshotFields(task *model.Task) []string {
	if task == nil {
		return nil
	}
	snapshotPaths := []string{task.PrivateData.RequestBodyPath, task.PrivateData.ImageBillingInputPath}
	task.PrivateData.ImageBillingInputPath = ""
	if plugin := task.PrivateData.PluginImage; plugin != nil {
		snapshotPaths = append(snapshotPaths, plugin.ResponseBodyPath)
		plugin.ResponseBodyPath = ""
	}
	if replay := task.PrivateData.ImageRetry; replay != nil {
		snapshotPaths = append(snapshotPaths, replay.BodyPath)
		replay.BodyPath, replay.BodySize, replay.RelayFormat = "", 0, ""
		replay.Submitting = false
	}
	task.PrivateData.RequestBodyPath = ""
	task.PrivateData.RequestContentType = ""
	task.PrivateData.RequestBodySize = 0
	task.PrivateData.RequestMethod = ""
	task.PrivateData.RequestPath = ""
	task.PrivateData.RequestQuery = ""
	task.PrivateData.RequestRelayFormat = ""
	return snapshotPaths
}

func removeInternalAsyncImageRequestSnapshot(snapshotPaths ...string) {
	for _, snapshotPath := range snapshotPaths {
		if snapshotPath != "" {
			_ = os.Remove(snapshotPath)
		}
	}
}
