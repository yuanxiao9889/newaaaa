package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
)

const XinfengBase = "https://xinfeng.best"

var xfTaskID = regexp.MustCompile(`^img_[a-zA-Z0-9_-]{4,120}$`)
var xfVersion = regexp.MustCompile(`(?i)(^|\s)--(v|version|niji)\s+([^\s]+)`)

type xfResponse struct {
	ID      string `json:"id"`
	TaskID  string `json:"task_id"`
	Status  string `json:"status"`
	Created int64  `json:"created"`
	Data    []struct {
		URL      string `json:"url"`
		Fallback string `json:"fallback_url"`
	} `json:"data"`
	MJ struct {
		TaskID  string             `json:"task_id"`
		Buttons []dto.ActionButton `json:"buttons"`
		Status  string             `json:"status"`
	} `json:"mj"`
	Error struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
}

func (r xfResponse) publicID() string {
	if xfTaskID.MatchString(r.ID) {
		return r.ID
	}
	if xfTaskID.MatchString(r.TaskID) {
		return r.TaskID
	}
	return ""
}

func xinfengPayload(path string, raw []byte) (map[string]any, error) {
	var in dto.MidjourneyRequest
	invalid := errors.New("unsupported Midjourney request")
	if common.Unmarshal(raw, &in) != nil {
		return nil, invalid
	}
	out := map[string]any{"model": "Midjourney-全系列", "n": 1, "response_format": "url"}
	switch path {
	case "/mj/submit/imagine":
		if len(in.Base64Array) != 0 || in.TaskId != "" || in.CustomId != "" || (in.BotType != "" && in.BotType != "MID_JOURNEY") {
			return nil, invalid
		}
		versions := xfVersion.FindAllStringSubmatch(in.Prompt, -1)
		if len(versions) > 1 {
			return nil, invalid
		}
		if len(versions) == 1 {
			v := versions[0]
			if strings.EqualFold(v[2], "niji") {
				if v[3] != "5" && v[3] != "6" && v[3] != "7" {
					return nil, invalid
				}
				out["niji_version"] = v[3]
			} else if v[3] == "9" || v[3] == "9.0" {
				out["model"] = "Midjourney v9"
			} else {
				out["version"] = v[3]
			}
		}
		prompt := strings.TrimSpace(xfVersion.ReplaceAllString(in.Prompt, ""))
		if prompt == "" {
			return nil, invalid
		}
		for _, field := range strings.Fields(strings.ToLower(prompt)) {
			switch field {
			case "--repeat", "--r", "--video", "--edit", "--4k", "--resolution":
				return nil, invalid
			}
		}
		out["operation"] = "imagine"
		out["prompt"] = prompt
	case "/mj/submit/action", "/mj/submit/change", "/mj/submit/simple-change":
		if path == "/mj/submit/simple-change" {
			parsed := ConvertSimpleChangeParams(in.Content)
			if parsed == nil {
				return nil, invalid
			}
			in = *parsed
		} else if path == "/mj/submit/action" {
			if CoverPlusActionToNormalAction(&in) != nil {
				return nil, invalid
			}
		}
		if !xfTaskID.MatchString(in.TaskId) {
			return nil, invalid
		}
		out["task_id"] = in.TaskId
		out["prompt"] = in.Action
		if in.CustomId != "" {
			out["operation"] = "action"
			out["custom_id"] = in.CustomId
		} else {
			switch in.Action {
			case constant.MjActionUpscale, constant.MjActionVariation:
				if in.Index < 1 || in.Index > 4 {
					return nil, invalid
				}
				out["index"] = in.Index
			case constant.MjActionReRoll:
			default:
				return nil, invalid
			}
			out["operation"] = strings.ToLower(in.Action)
		}
	default:
		return nil, invalid
	}
	return out, nil
}

// Only the fixed provider origin receives the channel secret. Artifact GETs use
// the gateway's separate, SSRF-protected image path without these headers.
func xinfengCall(ctx context.Context, path, auth, idem string, body []byte) (int, xfResponse, error) {
	var result xfResponse
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, XinfengBase+path, bytes.NewReader(body))
	if err != nil {
		return 0, result, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(auth, "Bearer "))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Prefer", "respond-async")
		req.Header.Set("Idempotency-Key", idem)
	}
	client := *GetHttpClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return 0, result, errors.New("image task transport error")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || common.Unmarshal(raw, &result) != nil {
		return resp.StatusCode, result, errors.New("invalid image task response")
	}
	return resp.StatusCode, result, nil
}

func submitXinfeng(ctx context.Context, path string, raw []byte, auth string) (*dto.MidjourneyResponseWithStatusCode, []byte, error) {
	out, err := xinfengPayload(path, raw)
	if err != nil {
		return MidjourneyErrorWithStatusCodeWrapper(constant.MjRequestError, "invalid_request", 400), nil, err
	}
	if _, ok := out["task_id"].(string); ok {
		// Parent lookup and ownership checks have already run in the MJ handler.
		modelName, _ := ctx.Value(xfParentModelKey{}).(string)
		if modelName != "Midjourney v9" && modelName != "Midjourney-全系列" {
			return MidjourneyErrorWithStatusCodeWrapper(constant.MjRequestError, "task_not_found", 400), nil, errors.New("unknown parent model")
		}
		out["model"] = modelName
	}
	body, err := common.Marshal(out)
	if err != nil {
		return MidjourneyErrorWithStatusCodeWrapper(4, "invalid_request", 400), nil, err
	}
	idem := "xf_" + common.GetUUID()
	status, r, err := xinfengCall(ctx, "/v1/images/generations", auth, idem, body)
	id := r.publicID()
	if id == "" && err == nil && status >= 400 && status < 500 && status != 408 && status != 409 && r.Error.Message != "" {
		reason := strings.ReplaceAll(r.Error.Message, auth, "[redacted]")
		rejected := MidjourneyErrorWithStatusCodeWrapper(constant.MjRequestError, reason, status)
		rejected.Response.RetryableRejection = (status == 429 || r.Error.Code == "provider_authorization_unavailable") && !MidjourneyPolicyDenied(reason)
		return rejected, nil, nil
	}
	// A lost acknowledgement is never a reason to replay a generation. Persist
	// its lookup key as the task handle and resolve it during normal polling.
	if id == "" {
		id = idem
	}
	accepted := dto.MidjourneyResponse{Code: 1, Result: id, Description: "submitted"}
	data, err := common.Marshal(accepted)
	return &dto.MidjourneyResponseWithStatusCode{StatusCode: 200, Response: accepted}, data, err
}

type xfParentModelKey struct{}

func WithXinfengParent(ctx context.Context, prompt string) context.Context {
	name := "Midjourney-全系列"
	if match := xfVersion.FindStringSubmatch(prompt); match != nil && (match[3] == "9" || match[3] == "9.0") {
		name = "Midjourney v9"
	}
	return context.WithValue(ctx, xfParentModelKey{}, name)
}

func FetchXinfengTask(ctx context.Context, key, handle string) (dto.MidjourneyDto, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	item := dto.MidjourneyDto{MjId: handle, Status: "IN_PROGRESS", Progress: "10%"}
	path := "/v1/images/tasks"
	if strings.HasPrefix(handle, "xf_") {
		path += "?idempotency_key=" + url.QueryEscape(handle)
	} else if xfTaskID.MatchString(handle) {
		path += "/" + handle
	} else {
		return item, errors.New("invalid image task ID")
	}
	status, r, err := xinfengCall(ctx, path, key, "", nil)
	if err != nil || status < 200 || status >= 300 {
		return item, fmt.Errorf("image task query HTTP %d", status)
	}
	id := r.publicID()
	if id == "" || (!strings.HasPrefix(handle, "xf_") && id != handle) {
		return item, errors.New("image task ID mismatch")
	}
	switch strings.ToUpper(r.Status) {
	case "FAILURE", "FAILED", "CANCELLED", "CANCELED", "EXPIRED":
		item.Status = "FAILURE"
		item.Progress = "100%"
		item.FailReason = strings.ReplaceAll(r.Error.Message, key, "[redacted]")
		if item.FailReason == "" {
			item.FailReason = "Image generation failed"
		}
		return item, nil
	case "SUCCEEDED", "COMPLETED", "SUCCESS", "DONE":
	default:
		return item, nil
	}
	status, result, err := xinfengCall(ctx, "/v1/images/tasks/"+id+"/result", key, "", nil)
	if err != nil || status != 200 || (result.publicID() != "" && result.publicID() != id) {
		return item, fmt.Errorf("image result query HTTP %d", status)
	}
	if len(result.Data) != 1 && len(result.Data) != 4 {
		return item, errors.New("incomplete image results")
	}
	for _, image := range result.Data {
		u, err := url.Parse(image.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return item, errors.New("invalid image result URL")
		}
		item.ImageUrls = append(item.ImageUrls, image.URL)
	}
	item.ImageUrl = item.ImageUrls[0]
	item.Status = "SUCCESS"
	item.Progress = "100%"
	item.FinishTime = time.Now().UnixMilli()
	item.Buttons = result.MJ.Buttons
	item.Properties = &dto.Properties{ImageUrls: item.ImageUrls, PublicID: id}
	return item, nil
}
