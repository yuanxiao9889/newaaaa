package gemini

import (
	"testing"

	"github.com/stretchr/testify/require"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func TestValidateGeminiImageOutputForBillingAcceptsImageWithZeroOutputTokens(t *testing.T) {
	info := &relaycommon.RelayInfo{
		Request: &dto.GeminiChatRequest{
			GenerationConfig: dto.GeminiChatGenerationConfig{
				ResponseModalities: []string{"TEXT", "IMAGE"},
			},
		},
	}
	resp := &dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{
			{
				Content: dto.GeminiChatContent{
					Parts: []dto.GeminiPart{
						{
							InlineData: &dto.GeminiInlineData{
								MimeType: "image/png",
								Data:     "abc123",
							},
						},
					},
				},
			},
		},
		UsageMetadata: dto.GeminiUsageMetadata{
			PromptTokenCount:     100,
			CandidatesTokenCount: 0,
			TotalTokenCount:      100,
		},
	}

	require.Nil(t, validateGeminiImageOutputForBilling(info, resp))
	resp.Candidates[0].Content.Parts = []dto.GeminiPart{
		{FileData: &dto.GeminiFileData{MimeType: "image/png", FileUri: "https://cdn.example/result.png"}},
		{Thought: true, FileData: &dto.GeminiFileData{MimeType: "image/png", FileUri: "https://cdn.example/thought.png"}},
	}
	require.Nil(t, validateGeminiImageOutputForBilling(info, resp))
	require.Equal(t, 1, geminiResponseImageCount(resp))
	resp.Candidates[0].Content.Parts = nil
	require.NotNil(t, validateGeminiImageOutputForBilling(info, resp))
}

func TestValidateGeminiImageOutputForBillingAllowsTextRequest(t *testing.T) {
	info := &relaycommon.RelayInfo{
		Request: &dto.GeminiChatRequest{
			GenerationConfig: dto.GeminiChatGenerationConfig{
				ResponseModalities: []string{"TEXT"},
			},
		},
	}
	resp := &dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{}},
		UsageMetadata: dto.GeminiUsageMetadata{
			PromptTokenCount:     100,
			CandidatesTokenCount: 0,
			TotalTokenCount:      100,
		},
	}

	if err := validateGeminiImageOutputForBilling(info, resp); err != nil {
		t.Fatalf("expected text-only request to pass image validation, got %v", err)
	}
}
