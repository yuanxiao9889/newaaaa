package relay

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const PluginAsyncImageFormat = "task_plugin_image"

func IsAsyncImageRequest(c *gin.Context) bool {
	if c == nil {
		return false
	}
	if c.GetBool("async_image_worker") {
		return false
	}
	asyncValue := strings.TrimSpace(c.Query("async"))
	if asyncValue == "" {
		return false
	}
	enabled, err := strconv.ParseBool(asyncValue)
	return err == nil && enabled
}

func IsAsyncGeminiImageRequest(c *gin.Context, request *dto.GeminiChatRequest) bool {
	if !IsAsyncImageRequest(c) || request == nil || request.IsStream(c.Request) {
		return false
	}
	if !strings.Contains(c.Request.URL.Path, "generateContent") {
		return false
	}
	for _, modality := range request.GenerationConfig.ResponseModalities {
		if strings.EqualFold(strings.TrimSpace(modality), "IMAGE") {
			return true
		}
	}
	return false
}

func validateAsyncImageTaskRequest(info *relaycommon.RelayInfo, request *dto.ImageRequest) *types.NewAPIError {
	if request == nil {
		return types.NewErrorWithStatusCode(fmt.Errorf("image request is required"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	// Limit each task to one generation; providers may return several images
	// for n=1. Count overrides obey the same request limit before channel setup.
	for _, providerParameters := range []bool{false, true} {
		count, err := request.ImageCount(providerParameters)
		if err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		if count > 1 {
			return types.NewErrorWithStatusCode(fmt.Errorf("async image tasks only support n=1"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	}
	return nil
}

func validateAsyncGeminiImageTaskRequest(request *dto.GeminiChatRequest) *types.NewAPIError {
	if request == nil {
		return types.NewErrorWithStatusCode(fmt.Errorf("gemini image request is required"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if request.GenerationConfig.CandidateCount != nil && *request.GenerationConfig.CandidateCount > 1 {
		return types.NewErrorWithStatusCode(fmt.Errorf("async gemini image tasks only support candidateCount=1"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	return nil
}

func asyncImageTaskAction(relayMode int) string {
	if relayMode == relayconstant.RelayModeImagesEdits {
		return constant.TaskActionImageEdit
	}
	return constant.TaskActionImageGenerate
}

func SubmitInternalAsyncImageTask(c *gin.Context, info *relaycommon.RelayInfo, request *dto.ImageRequest, native ...*NativeAsyncImageSnapshot) (ret *types.NewAPIError) {
	var autoSwitch *model.ChannelAutoSwitchTicket
	if len(native) > 0 && native[0] != nil {
		// The upstream already accepted this job. Even a local persistence
		// failure must not free its recovery probe for another generation.
		autoSwitch = service.AutoSwitchAttempt(c)
		service.DetachAutoSwitchAttempt(c)
	} else {
		// Queue admission has not contacted a provider; the worker will select
		// and own the actual upstream attempt when it starts the job.
		service.ReleaseAutoSwitchAttempt(c)
	}
	if err := validateAsyncImageTaskRequest(info, request); err != nil {
		return err
	}
	maxTasks := common.GetAsyncImageMaxUnfinishedTasks()
	if model.CountUnfinishedInternalAsyncImageTasks(maxTasks+1) >= maxTasks {
		return types.NewErrorWithStatusCode(fmt.Errorf("async image task queue is full"), types.ErrorCodeInvalidRequest, http.StatusTooManyRequests, types.ErrOptionWithSkipRetry())
	}
	if err := preConsumeAsyncImageBilling(c, info); err != nil {
		return err
	}
	defer func() {
		if ret != nil && info != nil && info.Billing != nil {
			info.Billing.Refund(c)
		}
	}()

	if info.TaskRelayInfo == nil {
		info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
	}
	if info.TaskRelayInfo.PublicTaskID == "" {
		info.TaskRelayInfo.PublicTaskID = model.GenerateTaskID()
	}
	service.InitializeMediaRetry(c, info)
	task := model.InitTask(constant.TaskPlatformInternalImage, info)
	task.PrivateData.MediaRetry = service.MediaRetry(c)
	task.PrivateData.TransferExecutionID = c.GetString("transfer_execution_id")
	task.PrivateData.AutoSwitch = autoSwitch
	task.Action = asyncImageTaskAction(info.RelayMode)
	task.Status = model.TaskStatusSubmitted
	task.Progress = taskcommon.ProgressSubmitted
	preConsumedQuota := info.FinalPreConsumedQuota
	if info.Billing != nil {
		preConsumedQuota = info.Billing.GetPreConsumedQuota()
	}
	if preConsumedQuota < 0 {
		preConsumedQuota = 0
	}
	task.Quota = preConsumedQuota
	task.PrivateData.AssetType = service.AsyncImageAssetType
	task.PrivateData.InternalAsync = true
	task.PrivateData.ResultURL = service.BuildAsyncImageContentURL(task.TaskID)
	task.PrivateData.RequestMethod = c.Request.Method
	task.PrivateData.RequestPath = c.Request.URL.Path
	task.PrivateData.RequestQuery = stripAsyncQuery(c.Request.URL.RawQuery)
	task.PrivateData.RequestContentType = c.Request.Header.Get("Content-Type")
	if original, exists := c.Get("async_image_original_content_type"); exists {
		task.PrivateData.RequestContentType, _ = original.(string)
	}
	task.PrivateData.RequestRelayFormat = string(types.RelayFormatOpenAIImage)
	if value, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists {
		if pinned, ok := value.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == pluginruntime.ProtocolOpenAIImage {
			task.PrivateData.RequestRelayFormat = PluginAsyncImageFormat
			task.PrivateData.Execution = service.TaskExecutionSnapshotFromContext(c)
		}
	}
	task.PrivateData.BillingSource = info.BillingSource
	task.PrivateData.SubscriptionId = info.SubscriptionId
	task.PrivateData.TokenId = info.TokenId
	task.TokenName = c.GetString("token_name")
	task.PrivateData.BillingState = service.TaskBillingStatePending
	task.PrivateData.UsageAccountingMode = model.TaskUsageAccountingFinal
	task.PrivateData.PreConsumedQuota = preConsumedQuota
	task.PrivateData.ActualQuota = 0
	task.PrivateData.BillingError = ""
	task.PrivateData.BillingUpdatedAt = time.Now().Unix()
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelPrice:              info.PriceData.ModelPrice,
		FixedPriceUnit:          info.PriceData.FixedPriceUnit,
		GroupRatio:              info.PriceData.GroupRatioInfo.GroupRatio,
		ModelRatio:              info.PriceData.ModelRatio,
		OtherRatios:             info.PriceData.OtherRatios(),
		OriginModelName:         info.OriginModelName,
		PerCallBilling:          info.PriceData.UsePrice,
		TieredSnapshot:          info.TieredBillingSnapshot,
		ImageTokenFallbackQuota: info.ImageTokenFallbackQuota,
		ImageTokenReserveUSD:    info.ImageTokenReserveUSD,
	}
	task.Data = service.BuildPendingAsyncImageTaskData(task)

	err := saveInternalAsyncImageReplay(c, task, info)
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if len(native) > 0 && native[0] != nil {
		if task.PrivateData.ImageRetry != nil {
			started := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
			if started.IsZero() {
				started = time.Now()
			}
			task.PrivateData.ImageRetry.StartedAtMS = started.UnixMilli()
			task.PrivateData.ImageRetry.AttemptStartedAtMS = native[0].attemptStartedAtMS
			task.PrivateData.ChannelRetryPath = append([]string(nil), c.GetStringSlice("use_channel")...)
			if len(task.PrivateData.ChannelRetryPath) == 0 {
				task.PrivateData.ChannelRetryPath = []string{strconv.Itoa(native[0].ChannelID)}
			}
		}
		err = SaveNativeAsyncImageSnapshot(task, native[0])
	}
	if err != nil {
		_ = os.Remove(task.PrivateData.ImageBillingInputPath)
		if replay := task.PrivateData.ImageRetry; replay != nil {
			_ = os.Remove(replay.BodyPath)
		}
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}

	if err = service.InsertImageTaskWithReferences(task); err != nil {
		_ = os.Remove(task.PrivateData.ImageBillingInputPath)
		_ = os.Remove(task.PrivateData.RequestBodyPath)
		if replay := task.PrivateData.ImageRetry; replay != nil {
			_ = os.Remove(replay.BodyPath)
		}
		return types.NewErrorWithStatusCode(err, types.ErrorCodeUpdateDataError, http.StatusInternalServerError)
	}

	c.JSON(http.StatusOK, dto.ImageAsyncSubmitResponse{
		TaskID:     task.TaskID,
		Status:     dto.ImageAsyncStatusSubmitted,
		StatusURL:  service.BuildAsyncImageStatusURL(task.TaskID),
		ContentURL: service.BuildAsyncImageContentURL(task.TaskID),
		ExpiresAt:  0,
	})
	return nil
}

func SubmitInternalAsyncGeminiImageTask(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeminiChatRequest) (ret *types.NewAPIError) {
	if err := validateAsyncGeminiImageTaskRequest(request); err != nil {
		service.ReleaseAutoSwitchAttempt(c)
		return err
	}
	return submitInternalAsyncProtocolImageTask(c, info, string(types.RelayFormatGemini), constant.TaskActionGeminiImage)
}

func submitInternalAsyncProtocolImageTask(c *gin.Context, info *relaycommon.RelayInfo, format, action string) (ret *types.NewAPIError) {
	service.ReleaseAutoSwitchAttempt(c)
	maxTasks := common.GetAsyncImageMaxUnfinishedTasks()
	if model.CountUnfinishedInternalAsyncImageTasks(maxTasks+1) >= maxTasks {
		return types.NewErrorWithStatusCode(fmt.Errorf("async image task queue is full"), types.ErrorCodeInvalidRequest, http.StatusTooManyRequests, types.ErrOptionWithSkipRetry())
	}
	if err := preConsumeAsyncImageBilling(c, info); err != nil {
		return err
	}
	defer func() {
		if ret != nil && info != nil && info.Billing != nil {
			info.Billing.Refund(c)
		}
	}()

	if info.TaskRelayInfo == nil {
		info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
	}
	info.TaskRelayInfo.PublicTaskID = model.GenerateTaskID()
	service.InitializeMediaRetry(c, info)
	task := model.InitTask(constant.TaskPlatformInternalImage, info)
	task.PrivateData.MediaRetry = service.MediaRetry(c)
	task.PrivateData.TransferExecutionID = c.GetString("transfer_execution_id")
	task.Action = action
	task.Status = model.TaskStatusSubmitted
	task.Progress = taskcommon.ProgressSubmitted
	preConsumedQuota := info.FinalPreConsumedQuota
	if info.Billing != nil {
		preConsumedQuota = info.Billing.GetPreConsumedQuota()
	}
	if preConsumedQuota < 0 {
		preConsumedQuota = 0
	}
	task.Quota = preConsumedQuota
	task.PrivateData.AssetType = service.AsyncImageAssetType
	task.PrivateData.InternalAsync = true
	task.PrivateData.ResultURL = service.BuildAsyncImageContentURL(task.TaskID)
	task.PrivateData.RequestMethod = c.Request.Method
	task.PrivateData.RequestPath = c.Request.URL.Path
	task.PrivateData.RequestQuery = stripAsyncQuery(c.Request.URL.RawQuery)
	task.PrivateData.RequestContentType = c.Request.Header.Get("Content-Type")
	task.PrivateData.RequestRelayFormat = format
	task.PrivateData.BillingSource = info.BillingSource
	task.PrivateData.SubscriptionId = info.SubscriptionId
	task.PrivateData.TokenId = info.TokenId
	task.TokenName = c.GetString("token_name")
	task.PrivateData.BillingState = service.TaskBillingStatePending
	task.PrivateData.UsageAccountingMode = model.TaskUsageAccountingFinal
	task.PrivateData.PreConsumedQuota = preConsumedQuota
	task.PrivateData.ActualQuota = 0
	task.PrivateData.BillingError = ""
	task.PrivateData.BillingUpdatedAt = time.Now().Unix()
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelPrice:              info.PriceData.ModelPrice,
		FixedPriceUnit:          info.PriceData.FixedPriceUnit,
		GroupRatio:              info.PriceData.GroupRatioInfo.GroupRatio,
		ModelRatio:              info.PriceData.ModelRatio,
		OtherRatios:             info.PriceData.OtherRatios(),
		OriginModelName:         info.OriginModelName,
		PerCallBilling:          info.PriceData.UsePrice,
		TieredSnapshot:          info.TieredBillingSnapshot,
		ImageTokenFallbackQuota: info.ImageTokenFallbackQuota,
		ImageTokenReserveUSD:    info.ImageTokenReserveUSD,
	}
	task.Data = service.BuildPendingAsyncImageTaskData(task)

	err := saveInternalAsyncImageReplay(c, task, info)
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if err = service.InsertImageTaskWithReferences(task); err != nil {
		_ = os.Remove(task.PrivateData.ImageBillingInputPath)
		_ = os.Remove(task.PrivateData.RequestBodyPath)
		return types.NewErrorWithStatusCode(err, types.ErrorCodeUpdateDataError, http.StatusInternalServerError)
	}

	c.JSON(http.StatusOK, dto.ImageAsyncSubmitResponse{
		TaskID:     task.TaskID,
		Status:     dto.ImageAsyncStatusSubmitted,
		StatusURL:  service.BuildAsyncImageStatusURL(task.TaskID),
		ContentURL: service.BuildAsyncImageContentURL(task.TaskID),
		ExpiresAt:  0,
	})
	return nil
}

func saveInternalAsyncImageReplay(c *gin.Context, task *model.Task, info *relaycommon.RelayInfo) error {
	path, size, err := saveInternalAsyncImageRequestSnapshot(c, task.TaskID)
	if err != nil {
		return err
	}
	if err = SaveImageBillingInput(task, info); err != nil {
		_ = os.Remove(path)
		return err
	}
	task.PrivateData.RequestBodyPath, task.PrivateData.RequestBodySize = path, size
	// Older callers without a replayable body retain GET-only recovery.
	if size > 0 {
		task.PrivateData.ImageRetry = &model.AsyncImageRetryState{
			BodyPath: path, BodySize: size, RelayFormat: task.PrivateData.RequestRelayFormat,
			Constraints: middleware.ImageRetryConstraints(c),
			SkipRetry:   service.ShouldSkipRetryAfterChannelAffinityFailure(c),
			UserGroup:   common.GetContextKeyString(c, constant.ContextKeyUserGroup),
		}
	} else {
		_ = os.Remove(path)
	}
	return nil
}

// Request-dependent prices need the same request facts after a worker restart.
// Token-only prices need no extra storage. Seal temporary pricing inputs and
// keep them separate from task records and provider polling tickets.
func SaveImageBillingInput(task *model.Task, info *relaycommon.RelayInfo) error {
	snap, input := info.TieredBillingSnapshot, info.BillingRequestInput
	if snap == nil || snap.TaskUsageBilling || input == nil {
		return nil
	}
	vars := billingexpr.UsedVarsByHash(snap.ExprString, snap.ExprHash)
	if !vars["param"] && !vars["header"] {
		return nil
	}
	frozen := billingexpr.RequestInput{ImageCount: input.ImageCount}
	if vars["param"] {
		frozen.Body = input.Body
	}
	if vars["header"] {
		frozen.Headers = input.Headers
	}
	raw, err := common.Marshal(frozen)
	if err != nil {
		return err
	}
	data, nonce, version, err := common.EncryptString(string(raw))
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(common.GetAsyncImageRequestStoragePath(), task.TaskID+"-billing-*")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "%s\n%s\n%s", version, nonce, data)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return err
	}
	task.PrivateData.ImageBillingInputPath = file.Name()
	return nil
}

func ReadImageBillingInput(path string) (*billingexpr.RequestInput, error) {
	sealed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(sealed), "\n", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid image billing input envelope")
	}
	raw, err := common.DecryptString(parts[2], parts[1], parts[0])
	if err != nil {
		return nil, err
	}
	var input billingexpr.RequestInput
	if err = common.UnmarshalJsonStr(raw, &input); err != nil {
		return nil, err
	}
	return &input, nil
}

func saveInternalAsyncImageRequestSnapshot(c *gin.Context, taskID string) (string, int64, error) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return "", 0, err
	}
	dir := filepath.Clean(common.GetAsyncImageRequestStoragePath())
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", 0, err
	}
	if _, err = storage.Seek(0, 0); err != nil {
		return "", 0, err
	}
	path := filepath.Join(dir, taskID+".body")
	tmpPath := path + ".tmp"
	file, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", 0, err
	}
	size, copyErr := file.ReadFrom(storage)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return "", 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", 0, closeErr
	}
	if _, err = storage.Seek(0, 0); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, err
	}
	if err = os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, err
	}
	return path, size, nil
}

func stripAsyncQuery(rawQuery string) string {
	if strings.TrimSpace(rawQuery) == "" {
		return ""
	}
	parts := strings.Split(rawQuery, "&")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		key := part
		if idx := strings.Index(part, "="); idx >= 0 {
			key = part[:idx]
		}
		if strings.EqualFold(key, "async") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "&")
}
