package service

import (
	"errors"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func ValidateOpenAIImageResponseForBilling(body []byte) error {
	var payload struct {
		Data dto.ImageDataList `json:"data"`
	}
	if err := common.Unmarshal(body, &payload); err != nil {
		return err
	}

	hasImage := false
	for _, item := range payload.Data {
		if strings.TrimSpace(item.Url) != "" || strings.TrimSpace(item.B64Json) != "" {
			hasImage = true
			break
		}
	}
	if !hasImage {
		return errors.New("image generation failed: upstream returned no image result")
	}

	return nil
}

// GeminiImageFileURL recognizes completed fileData images that the Images
// endpoint can deliver through the normal protected HTTP download path.
func GeminiImageFileURL(part *dto.GeminiPart) string {
	file := part.FileData
	if file == nil || !strings.HasPrefix(strings.ToLower(file.MimeType), "image/") {
		return ""
	}
	raw := strings.TrimSpace(file.FileUri)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return raw
}
