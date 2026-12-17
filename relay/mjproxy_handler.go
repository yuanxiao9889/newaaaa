package relay

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func RelayMidjourneyImage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	taskId := c.Param("id")
	ownerID := c.GetInt("id")
	if ownerID == 0 {
		ownerID, _ = strconv.Atoi(c.Query("uid"))
	}
	midjourneyTask := model.GetByMJId(ownerID, taskId)
	if midjourneyTask == nil ||
		(c.GetInt("id") == 0 && !service.VerifyMidjourneyImageAccess(midjourneyTask, c.Request.URL.Query(), time.Now())) {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "image_not_available",
		})
		return
	}
	if candidate := c.Query("candidate"); candidate != "" {
		idx, err := strconv.Atoi(candidate)
		var props dto.Properties
		if err != nil || common.UnmarshalJsonStr(midjourneyTask.Properties, &props) != nil || idx < 1 || idx > len(props.ImageUrls) || idx > 4 || props.PublicID == "" {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		midjourneyTask.ImageUrl = props.ImageUrls[idx-1]
	}
	var httpClient *http.Client
	var proxy string
	if channel, err := model.CacheGetChannel(midjourneyTask.ChannelId); err == nil {
		channelSetting := channel.GetSetting()
		proxy = channelSetting.Proxy
		if proxy != "" {
			if httpClient, err = service.GetHttpClientWithProxySettings(proxy, channelSetting); err != nil {
				c.JSON(400, gin.H{
					"error": "proxy_url_invalid",
				})
				return
			}
		}
	}
	if httpClient == nil {
		httpClient = service.GetSSRFProtectedHTTPClient()
	}
	var validateErr error
	if proxy == "" {
		validateErr = service.ValidateSSRFProtectedFetchURL(midjourneyTask.ImageUrl)
	} else {
		// 渠道代理路径的连接由代理侧建立，无法做拨号时逐 IP 校验，
		// 因此保留请求前的一次性 SSRF 校验。
		fetchSetting := system_setting.GetFetchSetting()
		validateErr = common.ValidateURLWithFetchSetting(midjourneyTask.ImageUrl, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain)
	}
	if validateErr != nil {
		c.JSON(http.StatusForbidden, gin.H{
			"error": fmt.Sprintf("request blocked: %v", validateErr),
		})
		return
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, midjourneyTask.ImageUrl, nil)
	if err != nil {
		c.AbortWithStatus(http.StatusBadGateway)
		return
	}
	for _, header := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
		request.Header.Set(header, c.GetHeader(header))
	}
	resp, err := httpClient.Do(request)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "http_get_image_failed",
		})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent &&
		resp.StatusCode != http.StatusNotModified && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		c.JSON(http.StatusBadGateway, gin.H{"error": "image_source_unavailable"})
		return
	}
	// 从Content-Type头获取MIME类型
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		// 如果无法确定内容类型，则默认为jpeg
		contentType = "image/jpeg"
	}
	// 设置响应的内容类型
	c.Writer.Header().Set("Content-Type", contentType)
	for _, header := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if value := resp.Header.Get(header); value != "" {
			c.Header(header, value)
		}
	}
	c.Status(resp.StatusCode)
	if c.Request.Method == http.MethodHead || resp.StatusCode == http.StatusNotModified {
		return
	}
	// 将图片流式传输到响应体
	_, err = io.Copy(c.Writer, resp.Body)
	if err != nil {
		log.Println(common.LogText("Failed to stream image: %v", err))
	}
	return
}

func RelayMidjourneyNotify(c *gin.Context) *dto.MidjourneyResponse {
	var midjRequest dto.MidjourneyDto
	err := common.UnmarshalBodyReusable(c, &midjRequest)
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "bind_request_body_failed",
			Properties:  nil,
			Result:      "",
		}
	}
	midjourneyTask := model.GetByOnlyMJId(midjRequest.MjId)
	if midjourneyTask == nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "midjourney_task_not_found",
			Properties:  nil,
			Result:      "",
		}
	}
	midjourneyTask.Progress = midjRequest.Progress
	midjourneyTask.PromptEn = midjRequest.PromptEn
	midjourneyTask.State = midjRequest.State
	midjourneyTask.SubmitTime = midjRequest.SubmitTime
	midjourneyTask.StartTime = midjRequest.StartTime
	midjourneyTask.FinishTime = midjRequest.FinishTime
	midjourneyTask.ImageUrl = midjRequest.ImageUrl
	midjourneyTask.VideoUrl = midjRequest.VideoUrl
	videoUrlsStr, _ := common.Marshal(midjRequest.VideoUrls)
	midjourneyTask.VideoUrls = string(videoUrlsStr)
	midjourneyTask.Status = midjRequest.Status
	midjourneyTask.FailReason = midjRequest.FailReason
	err = midjourneyTask.Update()
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "update_midjourney_task_failed",
		}
	}

	return nil
}

func coverMidjourneyTaskDto(c *gin.Context, originTask *model.Midjourney) (midjourneyTask dto.MidjourneyDto) {
	midjourneyTask.MjId = originTask.MjId
	midjourneyTask.Progress = originTask.Progress
	midjourneyTask.PromptEn = originTask.PromptEn
	midjourneyTask.State = originTask.State
	midjourneyTask.SubmitTime = originTask.SubmitTime
	midjourneyTask.StartTime = originTask.StartTime
	midjourneyTask.FinishTime = originTask.FinishTime
	midjourneyTask.ImageUrl = ""
	if originTask.ImageUrl != "" && setting.MjForwardUrlEnabled {
		midjourneyTask.ImageUrl = service.BuildMidjourneyImageURL(originTask)
		if originTask.Status != "SUCCESS" {
			midjourneyTask.ImageUrl += "&rand=" + strconv.FormatInt(time.Now().UnixNano(), 10)
		}
	} else {
		midjourneyTask.ImageUrl = originTask.ImageUrl
	}
	if originTask.VideoUrl != "" {
		midjourneyTask.VideoUrl = originTask.VideoUrl
	}
	midjourneyTask.Status = originTask.Status
	if originTask.Status == model.MidjourneyRetrying {
		midjourneyTask.Status = "SUBMITTED"
	}
	midjourneyTask.FailReason = originTask.UserFailReason()
	midjourneyTask.Action = originTask.Action
	midjourneyTask.Description = originTask.Description
	if midjourneyTask.FailReason != "" {
		midjourneyTask.Description = midjourneyTask.FailReason
	}
	midjourneyTask.Prompt = originTask.Prompt
	if originTask.Buttons != "" {
		var buttons []dto.ActionButton
		err := common.Unmarshal([]byte(originTask.Buttons), &buttons)
		if err == nil {
			midjourneyTask.Buttons = buttons
		}
	}
	if originTask.VideoUrls != "" {
		var videoUrls []dto.ImgUrls
		err := common.Unmarshal([]byte(originTask.VideoUrls), &videoUrls)
		if err == nil {
			midjourneyTask.VideoUrls = videoUrls
		}
	}
	if originTask.Properties != "" {
		var properties dto.Properties
		err := common.Unmarshal([]byte(originTask.Properties), &properties)
		if err == nil {
			if properties.PublicID != "" && len(properties.ImageUrls) > 0 {
				for i, link := range properties.ImageUrls {
					if setting.MjForwardUrlEnabled {
						if midjourneyTask.ImageUrl == "" {
							break
						}
						link = midjourneyTask.ImageUrl + "&candidate=" + strconv.Itoa(i+1)
					}
					midjourneyTask.ImageUrls = append(midjourneyTask.ImageUrls, link)
				}
				if len(midjourneyTask.ImageUrls) > 1 {
					midjourneyTask.ImageUrl = ""
				}
			}
			properties.ImageUrls = nil
			properties.PublicID = ""
			midjourneyTask.Properties = &properties
		}
	}
	return
}

func RelaySwapFace(c *gin.Context, info *relaycommon.RelayInfo) *dto.MidjourneyResponse {
	var swapFaceRequest dto.SwapFaceRequest
	err := common.UnmarshalBodyReusable(c, &swapFaceRequest)
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "bind_request_body_failed")
	}

	info.InitChannelMeta(c)

	if swapFaceRequest.SourceBase64 == "" || swapFaceRequest.TargetBase64 == "" {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "sour_base64_and_target_base64_is_required")
	}
	modelName := service.CovertMjpActionToModelName(constant.MjActionSwapFace)

	priceData, err := helper.ModelPriceHelperPerCall(c, info)
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: err.Error(),
		}
	}

	billing, quotaErr := service.PreConsumeMidjourneyTaskBilling(c, info, priceData.Quota)
	if quotaErr != nil {
		return quotaErr
	}
	defer billing.Refund(c)
	requestURL := getMjRequestPath(c.Request.URL.String())
	baseURL := c.GetString("base_url")
	fullRequestURL := fmt.Sprintf("%s%s", baseURL, requestURL)
	service.RequestPolicy(c).BeginAttempt(&model.Channel{Id: c.GetInt("channel_id")}, info.UsingGroup)
	mjResp, _, err := service.DoMidjourneyHttpRequest(c, time.Second*60, fullRequestURL)
	accepted := service.RecordMidjourneyPolicyResponse(c, mjResp, err)
	if err != nil {
		return &mjResp.Response
	}
	midjResponse := &mjResp.Response
	midjourneyTask := &model.Midjourney{
		UserId:      info.UserId,
		Code:        midjResponse.Code,
		Action:      constant.MjActionSwapFace,
		MjId:        midjResponse.Result,
		Prompt:      "InsightFace",
		PromptEn:    "",
		Description: midjResponse.Description,
		State:       "",
		SubmitTime:  info.StartTime.UnixNano() / int64(time.Millisecond),
		StartTime:   time.Now().UnixNano() / int64(time.Millisecond),
		FinishTime:  0,
		ImageUrl:    "",
		Status:      "",
		Progress:    "0%",
		FailReason:  "",
		ChannelId:   c.GetInt("channel_id"),
	}
	if !accepted {
		midjourneyTask.FailReason = midjResponse.Description
		midjourneyTask.Status = "FAILURE"
		midjourneyTask.Progress = "100%"
	}
	billingPrepared, billingErr := service.PrepareMidjourneyTaskBilling(
		info,
		midjourneyTask,
		priceData.Quota,
		mjResp.StatusCode == http.StatusOK && midjResponse.Code == 1,
	)
	if billingErr != nil {
		common.SysLog("error preparing Midjourney billing: " + billingErr.Error())
	}
	err = midjourneyTask.Insert()
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "insert_midjourney_task_failed")
	}
	billingApplied, billingErr := service.SettleMidjourneyTaskBilling(info, midjourneyTask, billingPrepared, billing)
	if billingErr != nil {
		common.SysLog(common.LogText("error settling Midjourney quota: %s", billingErr.Error()))
	}
	if accepted {
		service.MarkRequestPolicySuccess(c, nil)
	}
	if billingApplied {
		billingChannelID := midjourneyTask.GetBillingChannelId()
		tokenName := c.GetString("token_name")
		logContent := []*common.Message{common.NewMessage("Model fixed price {{model_price}}, group ratio {{group_ratio}}, action {{action}}", map[string]any{
			"model_price": fmt.Sprintf("%.2f", priceData.ModelPrice),
			"group_ratio": fmt.Sprintf("%.2f", priceData.GroupRatioInfo.GroupRatio),
			"action":      constant.MjActionSwapFace,
		})}
		other := service.GenerateMjOtherInfo(info, priceData)
		service.AppendRelayLogAdminInfo(c, info, other)
		model.RecordConsumeLog(c, info.UserId, model.RecordConsumeLogParams{
			ChannelId: billingChannelID,
			ModelName: modelName,
			TokenName: tokenName,
			Quota:     midjourneyTask.Quota,
			Content:   logContent,
			TokenId:   midjourneyTask.TokenId,
			Group:     info.UsingGroup,
			Other:     other,
		})
		model.UpdateUserUsedQuotaAndRequestCount(info.UserId, midjourneyTask.Quota)
		model.UpdateChannelUsedQuota(billingChannelID, midjourneyTask.Quota)
		insertMidjourneyAsyncTask(midjourneyTask, info, priceData, nil, nil)
	}
	if !accepted {
		service.WriteMidjourneyError(c, midjResponse, mjResp.StatusCode, info)
		return nil
	}
	c.Writer.WriteHeader(mjResp.StatusCode)
	respBody, err := common.Marshal(midjResponse)
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "unmarshal_response_body_failed")
	}
	_, err = io.Copy(c.Writer, bytes.NewBuffer(respBody))
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "copy_response_body_failed")
	}
	return nil
}

func RelayMidjourneyTaskImageSeed(c *gin.Context) *dto.MidjourneyResponse {
	taskId := c.Param("id")
	userId := c.GetInt("id")
	originTask := model.GetByMJId(userId, taskId)
	if originTask == nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_no_found")
	}
	channel, err := model.GetChannelById(originTask.ChannelId, true)
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "get_channel_info_failed")
	}
	if channel.Status != common.ChannelStatusEnabled {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, i18n.T(c, i18n.MsgRelayTaskChannelDisabled))
	}
	id, err := originTask.UpstreamID()
	if err != nil || middleware.SetupContextForSelectedChannel(c, channel, "") != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "get_channel_info_failed")
	}
	requestURL := strings.Replace(getMjRequestPath(c.Request.URL.String()), "/task/"+url.PathEscape(taskId)+"/", "/task/"+url.PathEscape(id)+"/", 1)
	fullRequestURL := fmt.Sprintf("%s%s", channel.GetBaseURL(), requestURL)
	midjResponseWithStatus, _, err := service.DoMidjourneyHttpRequest(c, time.Second*30, fullRequestURL)
	if err != nil {
		return &midjResponseWithStatus.Response
	}
	midjResponse := &midjResponseWithStatus.Response
	if midjResponseWithStatus.StatusCode != http.StatusOK || (midjResponse.Code != 1 && midjResponse.Code != 21 && midjResponse.Code != 22) {
		service.WriteMidjourneyError(c, midjResponse, midjResponseWithStatus.StatusCode, nil)
		return nil
	}
	c.Writer.WriteHeader(midjResponseWithStatus.StatusCode)
	respBody, err := common.Marshal(midjResponse)
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "unmarshal_response_body_failed")
	}
	service.IOCopyBytesGracefully(c, nil, respBody)
	return nil
}

func RelayMidjourneyTask(c *gin.Context, relayMode int) *dto.MidjourneyResponse {
	userId := c.GetInt("id")
	var err error
	var respBody []byte
	switch relayMode {
	case relayconstant.RelayModeMidjourneyTaskFetch:
		taskId := c.Param("id")
		originTask := model.GetByMJId(userId, taskId)
		if originTask == nil {
			return &dto.MidjourneyResponse{
				Code:        4,
				Description: "task_no_found",
			}
		}
		midjourneyTask := coverMidjourneyTaskDto(c, originTask)
		respBody, err = common.Marshal(midjourneyTask)
		if err != nil {
			return &dto.MidjourneyResponse{
				Code:        4,
				Description: "unmarshal_response_body_failed",
			}
		}
	case relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		var condition = struct {
			IDs []string `json:"ids"`
		}{}
		err = c.BindJSON(&condition)
		if err != nil {
			return &dto.MidjourneyResponse{
				Code:        4,
				Description: "do_request_failed",
			}
		}
		var tasks []dto.MidjourneyDto
		if len(condition.IDs) != 0 {
			originTasks := model.GetByMJIds(userId, condition.IDs)
			for _, originTask := range originTasks {
				midjourneyTask := coverMidjourneyTaskDto(c, originTask)
				tasks = append(tasks, midjourneyTask)
			}
		}
		if tasks == nil {
			tasks = make([]dto.MidjourneyDto, 0)
		}
		respBody, err = common.Marshal(tasks)
		if err != nil {
			return &dto.MidjourneyResponse{
				Code:        4,
				Description: "unmarshal_response_body_failed",
			}
		}
	}

	c.Writer.Header().Set("Content-Type", "application/json")

	_, err = io.Copy(c.Writer, bytes.NewBuffer(respBody))
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "copy_response_body_failed",
		}
	}
	return nil
}

// MidjourneySubmission owns one reservation for the entire channel selection
// loop. A successful settlement makes the deferred refund a no-op.
type MidjourneySubmission struct {
	Cycle     service.ChannelRetryCycle
	startedAt time.Time
	billing   *service.BillingSession
}

func (s *MidjourneySubmission) Refund(c *gin.Context) {
	if s.billing != nil {
		s.billing.Refund(c)
	}
}

func RelayMidjourneySubmit(c *gin.Context, relayInfo *relaycommon.RelayInfo) *dto.MidjourneyResponse {
	var submission MidjourneySubmission
	defer submission.Refund(c)
	return submission.Submit(c, relayInfo)
}

func (s *MidjourneySubmission) Submit(c *gin.Context, relayInfo *relaycommon.RelayInfo) *dto.MidjourneyResponse {
	consumeQuota := true
	var midjRequest dto.MidjourneyRequest
	err := common.UnmarshalBodyReusable(c, &midjRequest)
	if err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "bind_request_body_failed")
	}

	if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyAction { // midjourney plus，需要从customId中获取任务信息
		mjErr := service.CoverPlusActionToNormalAction(&midjRequest)
		if mjErr != nil {
			return mjErr
		}
		relayInfo.RelayMode = relayconstant.RelayModeMidjourneyChange
	}
	if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyVideo {
		midjRequest.Action = constant.MjActionVideo
	}

	if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyImagine { //绘画任务，此类任务可重复
		if midjRequest.Prompt == "" {
			return service.MidjourneyErrorWrapper(constant.MjRequestError, "prompt_is_required")
		}
		midjRequest.Action = constant.MjActionImagine
	} else if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyDescribe { //按图生文任务，此类任务可重复
		midjRequest.Action = constant.MjActionDescribe
	} else if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyEdits { //编辑任务，此类任务可重复
		midjRequest.Action = constant.MjActionEdits
	} else if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyShorten { //缩短任务，此类任务可重复，plus only
		midjRequest.Action = constant.MjActionShorten
	} else if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyBlend { //绘画任务，此类任务可重复
		midjRequest.Action = constant.MjActionBlend
	} else if relayInfo.RelayMode == relayconstant.RelayModeMidjourneyUpload { //绘画任务，此类任务可重复
		midjRequest.Action = constant.MjActionUpload
	}
	if midjRequest.TaskId != "" || relayInfo.RelayMode == relayconstant.RelayModeMidjourneySimpleChange ||
		relayInfo.RelayMode == relayconstant.RelayModeMidjourneyChange || relayInfo.RelayMode == relayconstant.RelayModeMidjourneyModal {
		mjId := midjRequest.TaskId
		switch relayInfo.RelayMode {
		case relayconstant.RelayModeMidjourneyChange:
			if midjRequest.Action == "" {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "action_is_required")
			}
			if midjRequest.Index == 0 {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "index_is_required")
			}
		case relayconstant.RelayModeMidjourneySimpleChange:
			params := service.ConvertSimpleChangeParams(midjRequest.Content)
			if params == nil || (mjId != "" && mjId != params.TaskId) {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "content_parse_failed")
			}
			mjId = params.TaskId
			midjRequest.Action = params.Action
			c.Set("mj_simple_change", true)
		case relayconstant.RelayModeMidjourneyModal:
			midjRequest.Action = constant.MjActionModal
		}
		if mjId == "" {
			return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_id_is_required")
		}
		originTask := model.GetByMJId(relayInfo.UserId, mjId)
		if originTask == nil {
			return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_not_found")
		} else { //原任务的Status=SUCCESS，则可以做放大UPSCALE、变换VARIATION等动作，此时必须使用原来的请求地址才能正确处理
			if setting.MjActionCheckSuccessEnabled {
				if originTask.Status != "SUCCESS" && relayInfo.RelayMode != relayconstant.RelayModeMidjourneyModal {
					return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_status_not_success")
				}
			}
			id, err := originTask.UpstreamID()
			if err != nil || originTask.Status == model.MidjourneyRetrying {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_status_not_success")
			}
			c.Set("mj_upstream_task_id", id)
			channel, err := model.GetChannelById(originTask.ChannelId, true)
			if err != nil {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "get_channel_info_failed")
			}
			if channel.Status != common.ChannelStatusEnabled {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, i18n.T(c, i18n.MsgRelayTaskChannelDisabled))
			}
			if strings.TrimRight(channel.GetBaseURL(), "/") == service.XinfengBase {
				var props dto.Properties
				if common.UnmarshalJsonStr(originTask.Properties, &props) != nil || props.PublicID == "" {
					return service.MidjourneyErrorWrapper(constant.MjRequestError, "task_not_found")
				}
				c.Set("mj_upstream_task_id", props.PublicID)
				c.Request = c.Request.WithContext(service.WithXinfengParent(c.Request.Context(), originTask.Prompt))
			}
			if channelErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); channelErr != nil {
				return service.MidjourneyErrorWrapper(constant.MjRequestError, "get_channel_info_failed")
			}
			logger.LogDebug(c, "Midjourney action uses origin channel: id=%s, base_url=%s", strconv.Itoa(originTask.ChannelId), channel.GetBaseURL())
		}
		midjRequest.Prompt = originTask.Prompt
	}

	if midjRequest.Action == constant.MjActionInPaint || midjRequest.Action == constant.MjActionCustomZoom {
		consumeQuota = false
	}

	//baseURL := common.ChannelBaseURLs[channelType]
	requestURL := getMjRequestPath(c.Request.URL.String())

	baseURL := c.GetString("base_url")

	//midjRequest.NotifyHook = "http://127.0.0.1:3000/mj/notify"

	fullRequestURL := fmt.Sprintf("%s%s", baseURL, requestURL)

	modelName := service.CovertMjpActionToModelName(midjRequest.Action)

	relayInfo.InitChannelMeta(c)
	priceData, err := helper.ModelPriceHelperPerCall(c, relayInfo)
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: err.Error(),
		}
	}

	if consumeQuota {
		if s.billing == nil {
			var quotaErr *dto.MidjourneyResponse
			s.billing, quotaErr = service.PreConsumeMidjourneyTaskBilling(c, relayInfo, priceData.Quota)
			if quotaErr != nil {
				return quotaErr
			}
		} else if err := s.billing.ReserveBeforeSubmit(priceData.Quota); err != nil {
			return service.MidjourneyErrorWrapper(constant.MjRequestError, "pre_consume_quota_failed")
		}
	}

	constraints := service.GetChannelConstraints(c)
	_, pinned, _ := constraints.ResolvedPin()
	canReplay := !pinned && !service.ShouldSkipRetryAfterChannelAffinityFailure(c) &&
		service.IndependentMidjourneyRequest(relayInfo.RelayMode, &midjRequest)
	c.Set("mj_capture_submit", canReplay)
	if s.startedAt.IsZero() {
		if canReplay {
			c.Set("mj_independent", true)
			service.InitializeMediaRetry(c, relayInfo)
		}
		s.startedAt = time.Now()
		s.Cycle = service.MidjourneyRetryCycle(service.MediaRetry(c), s.startedAt)
	}
	service.AppendUsedChannel(c, c.GetInt("channel_id"))
	if err := service.BeginMediaRetryDispatch(c); err != nil {
		return service.MidjourneyErrorWrapper(constant.MjRequestError, "retry_budget_exhausted")
	}
	service.RequestPolicy(c).BeginAttempt(&model.Channel{Id: c.GetInt("channel_id")}, relayInfo.UsingGroup)
	midjResponseWithStatus, responseBody, err := service.DoMidjourneyHttpRequest(c, time.Second*60, fullRequestURL)
	accepted := service.RecordMidjourneyPolicyResponse(c, midjResponseWithStatus, err)
	if err != nil {
		return &midjResponseWithStatus.Response
	}
	midjResponse := &midjResponseWithStatus.Response
	if midjResponse.UpstreamQuotaExhausted {
		// No task was accepted, so do not persist a task or write a response yet.
		return midjResponse
	}

	// 文档：https://github.com/novicezk/midjourney-proxy/blob/main/docs/api.md
	//1-提交成功
	// 21-任务已存在（处理中或者有结果了） {"code":21,"description":"任务已存在","result":"0741798445574458","properties":{"status":"SUCCESS","imageUrl":"https://xxxx"}}
	// 22-排队中 {"code":22,"description":"排队中，前面还有1个任务","result":"0741798445574458","properties":{"numberOfQueues":1,"discordInstanceId":"1118138338562560102"}}
	// 23-队列已满，请稍后再试 {"code":23,"description":"队列已满，请稍后尝试","result":"14001929738841620","properties":{"discordInstanceId":"1118138338562560102"}}
	// 24-prompt包含敏感词 {"code":24,"description":"可能包含敏感词","properties":{"promptEn":"nude body","bannedWord":"nude"}}
	// other: 提交错误，description为错误描述
	midjourneyTask := &model.Midjourney{
		UserId:      relayInfo.UserId,
		Code:        midjResponse.Code,
		Action:      midjRequest.Action,
		MjId:        midjResponse.Result,
		Prompt:      midjRequest.Prompt,
		PromptEn:    "",
		Description: midjResponse.Description,
		State:       "",
		SubmitTime:  time.Now().UnixNano() / int64(time.Millisecond),
		StartTime:   0,
		FinishTime:  0,
		ImageUrl:    "",
		Status:      "",
		Progress:    "0%",
		FailReason:  "",
		ChannelId:   c.GetInt("channel_id"),
	}
	if midjResponse.Code == 3 {
		//无实例账号自动禁用渠道（No available account instance）
		channel, err := model.GetChannelById(midjourneyTask.ChannelId, true)
		if err != nil {
			common.SysLog(common.LogText("get_channel_null: %s", err.Error()))
		}
		if channel != nil && channel.GetAutoBan() && common.AutomaticDisableChannelEnabled {
			service.DisableChannel(*kittypes.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
				common.GetContextKeyString(c, constant.ContextKeyChannelKey), true), "No available account instance")
			service.RequestPolicy(c).AddEvent(service.PolicyEvent{ChannelID: midjourneyTask.ChannelId, Decision: service.PolicyDecision{Action: "stop", Reason: "task_failed", Source: "upstream"}, Health: "channel_disable_requested"})
		}
	}
	if midjResponse.RetryableRejection {
		return midjResponse
	}
	if !accepted {
		// Rejected submissions are terminal; do not poll them as queued jobs.
		midjourneyTask.FailReason = midjResponse.Description
		midjourneyTask.Status = "FAILURE"
		midjourneyTask.Progress = "100%"
		consumeQuota = false
	}

	if midjResponse.Code == 21 { //21-任务已存在（处理中或者有结果了）
		// 将 properties 转换为一个 map
		properties, ok := midjResponse.Properties.(map[string]any)
		if ok {
			imageUrl, ok1 := properties["imageUrl"].(string)
			status, ok2 := properties["status"].(string)
			if ok1 && ok2 {
				midjourneyTask.ImageUrl = imageUrl
				midjourneyTask.Status = status
				if status == "SUCCESS" {
					midjourneyTask.Progress = "100%"
					midjourneyTask.StartTime = time.Now().UnixNano() / int64(time.Millisecond)
					midjourneyTask.FinishTime = time.Now().UnixNano() / int64(time.Millisecond)
					midjResponse.Code = 1
				}
			}
		}
		//修改返回值
		if midjRequest.Action != constant.MjActionInPaint && midjRequest.Action != constant.MjActionCustomZoom {
			newBody := strings.Replace(string(responseBody), `"code":21`, `"code":1`, -1)
			responseBody = []byte(newBody)
		}
	}
	if accepted && midjResponse.Code == 1 && midjRequest.Action == "UPLOAD" {
		midjourneyTask.Progress = "100%"
		midjourneyTask.Status = "SUCCESS"
	}
	billingPrepared, billingErr := service.PrepareMidjourneyTaskBilling(
		relayInfo,
		midjourneyTask,
		priceData.Quota,
		consumeQuota && midjResponseWithStatus.StatusCode == http.StatusOK,
	)
	if billingErr != nil {
		common.SysLog("error preparing Midjourney billing: " + billingErr.Error())
	}
	err = midjourneyTask.Insert()
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "insert_midjourney_task_failed",
		}
	}
	billingApplied, billingErr := service.SettleMidjourneyTaskBilling(relayInfo, midjourneyTask, billingPrepared, s.billing)
	if billingErr != nil {
		common.SysLog(common.LogText("error settling Midjourney quota: %s", billingErr.Error()))
	}
	if accepted {
		service.MarkRequestPolicySuccess(c, nil)
	}
	if billingApplied {
		billingChannelID := midjourneyTask.GetBillingChannelId()
		tokenName := c.GetString("token_name")
		logContent := []*common.Message{common.NewMessage("Model fixed price {{model_price}}, group ratio {{group_ratio}}, action {{action}}, ID {{id}}", map[string]any{
			"model_price": fmt.Sprintf("%.2f", priceData.ModelPrice),
			"group_ratio": fmt.Sprintf("%.2f", priceData.GroupRatioInfo.GroupRatio),
			"action":      midjRequest.Action,
			"id":          midjResponse.Result,
		})}
		other := service.GenerateMjOtherInfo(relayInfo, priceData)
		service.AppendRelayLogAdminInfo(c, relayInfo, other)
		model.RecordConsumeLog(c, relayInfo.UserId, model.RecordConsumeLogParams{
			ChannelId: billingChannelID,
			ModelName: modelName,
			TokenName: tokenName,
			Quota:     midjourneyTask.Quota,
			Content:   logContent,
			TokenId:   midjourneyTask.TokenId,
			Group:     relayInfo.UsingGroup,
			Other:     other,
		})
		model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, midjourneyTask.Quota)
		model.UpdateChannelUsedQuota(billingChannelID, midjourneyTask.Quota)
		if midjResponse.Code == 1 || midjResponse.Code == 22 {
			var retry *model.MidjourneyRetryState
			if canReplay && midjourneyTask.Progress != "100%" {
				body, _ := c.Get("mj_submit_body")
				if payload, ok := body.([]byte); ok {
					retry = &model.MidjourneyRetryState{
						Path: getMjRequestPath(c.Request.URL.Path), Body: payload, Filters: constraints.Filters,
						StartedAtMS: s.startedAt.UnixMilli(), CycleStart: s.Cycle.Start, HD: c.GetBool("mj_hd"),
					}
					for _, used := range c.GetStringSlice("use_channel") {
						if id, err := strconv.Atoi(used); err == nil {
							retry.Tried = append(retry.Tried, id)
						}
					}
				}
			}
			insertMidjourneyAsyncTask(midjourneyTask, relayInfo, priceData, retry, service.MediaRetry(c))
		}
	}

	if !accepted {
		service.WriteMidjourneyError(c, midjResponse, midjResponseWithStatus.StatusCode, relayInfo)
		return nil
	}
	if midjResponse.Code == 22 { //22-排队中，说明任务已存在
		//修改返回值
		newBody := strings.Replace(string(responseBody), `"code":22`, `"code":1`, -1)
		responseBody = []byte(newBody)
	}
	//resp.Body = io.NopCloser(bytes.NewBuffer(responseBody))
	bodyReader := io.NopCloser(bytes.NewBuffer(responseBody))

	//for k, v := range resp.Header {
	//	c.Writer.Header().Set(k, v[0])
	//}
	c.Writer.WriteHeader(midjResponseWithStatus.StatusCode)

	_, err = io.Copy(c.Writer, bodyReader)
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "copy_response_body_failed",
		}
	}
	err = bodyReader.Close()
	if err != nil {
		return &dto.MidjourneyResponse{
			Code:        4,
			Description: "close_response_body_failed",
		}
	}
	return nil
}

type taskChangeParams struct {
	ID     string
	Action string
	Index  int
}

func getMjRequestPath(path string) string {
	requestURL := path
	if strings.Contains(requestURL, "/mj-") {
		urls := strings.Split(requestURL, "/mj/")
		if len(urls) < 2 {
			return requestURL
		}
		requestURL = "/mj/" + urls[1]
	}
	return requestURL
}

func insertMidjourneyAsyncTask(mjTask *model.Midjourney, relayInfo *relaycommon.RelayInfo, priceData types.PriceData, retry *model.MidjourneyRetryState, media *model.MediaRetryState) {
	if mjTask == nil || mjTask.MjId == "" {
		return
	}
	if _, exists, err := model.GetByTaskId(mjTask.UserId, mjTask.MjId); err != nil {
		common.SysLog(fmt.Sprintf("check midjourney async task failed: %s, %s", mjTask.MjId, err.Error()))
		return
	} else if exists {
		return
	}
	asyncTask := service.NewMidjourneyAsyncTask(mjTask, relayInfo, priceData)
	if asyncTask == nil {
		return
	}
	asyncTask.PrivateData.MidjourneyRetry = retry
	asyncTask.PrivateData.MediaRetry = media
	if err := asyncTask.Insert(); err != nil {
		common.SysLog(fmt.Sprintf("insert midjourney async task failed: %s, %s", mjTask.MjId, err.Error()))
	}
}
