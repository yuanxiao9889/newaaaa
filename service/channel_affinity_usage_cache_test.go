package service

import (
	"fmt"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var channelAffinityTestSeq atomic.Int64

func affinityTestKeys(t *testing.T) (string, string) {
	t.Helper()
	key := fmt.Sprintf("%s:%d", t.Name(), channelAffinityTestSeq.Add(1))
	return key, key
}

func buildChannelAffinityStatsContextForTest(ruleName, usingGroup, keyFP string) *gin.Context {
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	setChannelAffinityContext(ctx, channelAffinityMeta{
		CacheKey:       fmt.Sprintf("test:%s:%s:%s", ruleName, usingGroup, keyFP),
		TTLSeconds:     600,
		RuleName:       ruleName,
		UsingGroup:     usingGroup,
		KeyFingerprint: keyFP,
	})
	return ctx
}

func TestObserveChannelAffinityUsageCacheByRelayFormat_ClaudeMode(t *testing.T) {
	ruleName, keyFP := affinityTestKeys(t)
	usingGroup := "default"
	ctx := buildChannelAffinityStatsContextForTest(ruleName, usingGroup, keyFP)

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 40,
		TotalTokens:      140,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 30,
		},
	}

	ObserveChannelAffinityUsageCacheByRelayFormat(ctx, usage, types.RelayFormatClaude)
	stats := GetChannelAffinityUsageCacheStats(ruleName, usingGroup, keyFP)

	require.EqualValues(t, 1, stats.Total)
	require.EqualValues(t, 1, stats.Hit)
	require.EqualValues(t, 100, stats.PromptTokens)
	require.EqualValues(t, 40, stats.CompletionTokens)
	require.EqualValues(t, 140, stats.TotalTokens)
	require.EqualValues(t, 30, stats.CachedTokens)
	require.Equal(t, cacheTokenRateModeCachedOverPromptPlusCached, stats.CachedTokenRateMode)
}

func TestObserveChannelAffinityUsageCacheByRelayFormat_MixedMode(t *testing.T) {
	ruleName, keyFP := affinityTestKeys(t)
	usingGroup := "default"
	ctx := buildChannelAffinityStatsContextForTest(ruleName, usingGroup, keyFP)

	openAIUsage := &dto.Usage{
		PromptTokens: 100,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 10,
		},
	}
	claudeUsage := &dto.Usage{
		PromptTokens: 80,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 20,
		},
	}

	ObserveChannelAffinityUsageCacheByRelayFormat(ctx, openAIUsage, types.RelayFormatOpenAI)
	ObserveChannelAffinityUsageCacheByRelayFormat(ctx, claudeUsage, types.RelayFormatClaude)
	stats := GetChannelAffinityUsageCacheStats(ruleName, usingGroup, keyFP)

	require.EqualValues(t, 2, stats.Total)
	require.EqualValues(t, 2, stats.Hit)
	require.EqualValues(t, 180, stats.PromptTokens)
	require.EqualValues(t, 30, stats.CachedTokens)
	require.Equal(t, cacheTokenRateModeMixed, stats.CachedTokenRateMode)
}

func TestObserveChannelAffinityUsageCacheByRelayFormat_UnsupportedModeKeepsEmpty(t *testing.T) {
	ruleName, keyFP := affinityTestKeys(t)
	usingGroup := "default"
	ctx := buildChannelAffinityStatsContextForTest(ruleName, usingGroup, keyFP)

	usage := &dto.Usage{
		PromptTokens: 100,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 25,
		},
	}

	ObserveChannelAffinityUsageCacheByRelayFormat(ctx, usage, types.RelayFormatGemini)
	stats := GetChannelAffinityUsageCacheStats(ruleName, usingGroup, keyFP)

	require.EqualValues(t, 1, stats.Total)
	require.EqualValues(t, 1, stats.Hit)
	require.EqualValues(t, 25, stats.CachedTokens)
	require.Equal(t, "", stats.CachedTokenRateMode)
}

func TestCanvasCacheConsecutiveLongMiss(t *testing.T) {
	var stats canvasCounters
	m := channelAffinityMeta{ModelName: "gpt-6.3-astra", KeyFingerprint: "a", CanvasKind: "agent"}
	usage := &dto.Usage{PromptTokens: 5000}
	for i := range 6 {
		require.Equal(t, i == 4, stats.record(1000+int64(i), m, 260, usage))
	}
	require.False(t, stats.record(1010, m, 368, usage))
	usage.PromptTokensDetails.CachedTokens = 4500
	require.False(t, stats.record(1020, m, 260, usage))
	usage.PromptTokensDetails.CachedTokens = 0
	for i := range 4 {
		require.False(t, stats.record(1030+int64(i), m, 260, usage))
	}
	require.False(t, stats.record(2000, m, 260, usage))
	require.Len(t, stats.snapshot(), 2)
	for _, sample := range stats.snapshot() {
		if sample.Channel == 260 {
			require.EqualValues(t, 1, sample.Alerts)
			require.EqualValues(t, 1, sample.Hits)
			require.EqualValues(t, 4500, sample.Cached)
			require.EqualValues(t, 12, sample.Requests)
		}
	}
}

func TestCanvasCacheColdSequence(t *testing.T) {
	var stats canvasCounters
	m := channelAffinityMeta{ModelName: "gpt-6.3-astra", CacheKey: "principal", CanvasPrefix: [32]byte{1}, CanvasKind: "shots"}
	usage := &dto.Usage{PromptTokens: 24000}
	misses := func() {
		for range 5 {
			stats.record(1000, m, 260, usage)
		}
	}
	misses()
	other := m
	other.CacheKey = "someone-else"
	require.False(t, stats.claimPeer(1001, other, 260))
	other = m
	other.CanvasPrefix[0] = 2
	require.False(t, stats.claimPeer(1001, other, 260))
	require.False(t, stats.claimPeer(1001, m, 368))
	usage.PromptTokensDetails.CachedTokens = 3328
	stats.record(1000, m, 260, usage)
	require.EqualValues(t, 1, stats.snapshot()[0].LowCoverage)
	require.False(t, stats.claimPeer(1001, m, 260))
	usage.PromptTokensDetails.CachedTokens = 0
	misses()
	stats.record(1000, other, 260, usage)
	require.False(t, stats.claimPeer(1001, m, 260))
	misses()
	stats.record(1000, m, 260, &dto.Usage{PromptTokens: 270})
	require.False(t, stats.claimPeer(1001, m, 260))
	misses()
	require.False(t, stats.claimPeer(1601, m, 260))
	require.True(t, stats.claimPeer(1001, m, 260))
	for range 6 {
		stats.record(1002, m, 368, usage)
	}
	require.False(t, stats.claimPeer(1003, m, 368))
}
