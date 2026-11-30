package service

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadedImageSizeBoundary(t *testing.T) {
	png, err := base64.StdEncoding.DecodeString(testMidjourneyPNG)
	require.NoError(t, err)
	size := int64(len(png))
	for _, header := range []string{"application/octet-stream; charset=binary", "text/plain", "image/jpeg", ""} {
		for _, length := range []int64{size, -1} {
			resp := &http.Response{StatusCode: http.StatusOK, ContentLength: length, Header: http.Header{"Content-Type": {header}}, Body: io.NopCloser(bytes.NewReader(png))}
			mimeType, encoded, err := encodeDownloadedImage(resp, size)
			require.NoError(t, err)
			assert.Equal(t, "image/png", mimeType)
			assert.Equal(t, testMidjourneyPNG, encoded)
			resp.Body = io.NopCloser(bytes.NewReader(png))
			_, _, err = encodeDownloadedImage(resp, size-1)
			require.ErrorContains(t, err, "exceeds maximum allowed size")
		}
	}
}

func TestValidateOpenAIImageResponseForBillingObjectData(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		valid bool
	}{
		{"URL image", `{"data":{"url":"https://example.com/image.png"}}`, true},
		{"base64 image", `{"data":{"b64_json":"abc123"},"usage":{"output_tokens":80}}`, true},
		{"empty object", `{"data":{}}`, false},
		{"blank image", `{"data":{"url":"  "}}`, false},
		{"zero output tokens", `{"data":{"b64_json":"abc123"},"usage":{"output_tokens":0}}`, true},
		{"measured completion tokens", `{"data":[{"url":"https://example.com/image.png"}],"usage":{"input_tokens":0,"output_tokens":0,"prompt_tokens":19,"completion_tokens":1001,"total_tokens":1020}}`, true},
		{"empty image with measured tokens", `{"data":[{"url":"","b64_json":""}],"usage":{"output_tokens":0,"completion_tokens":1001}}`, false},
		{"negative output tokens", `{"data":{"url":"https://example.com/image.png"},"usage":{"output_tokens":-1,"completion_tokens":1001}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOpenAIImageResponseForBilling([]byte(tc.body))
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestValidateOpenAIImageResponseForBillingRejectsMissingImage(t *testing.T) {
	body := []byte(`{
		"created": 1710000000,
		"data": [],
		"usage": {"input_tokens": 120, "output_tokens": 80, "total_tokens": 200}
	}`)

	if err := ValidateOpenAIImageResponseForBilling(body); err == nil {
		t.Fatal("expected image response without image data to be rejected")
	}
}

func TestValidateOpenAIImageResponseForBillingAllowsLegacyImageWithoutUsage(t *testing.T) {
	body := []byte(`{
		"created": 1710000000,
		"data": [{"b64_json": "abc123"}]
	}`)

	if err := ValidateOpenAIImageResponseForBilling(body); err != nil {
		t.Fatalf("expected legacy image response without usage to pass, got %v", err)
	}
}
