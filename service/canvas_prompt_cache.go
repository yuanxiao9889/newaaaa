package service

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// An untrusted cache hint conveys no authority. Separate even identical client
// keys by authenticated principal, model and billing group. Never pin retries.
var canvasHint = regexp.MustCompile("^oopii-v1-(agent|script|shots|source|text)-[0-9a-f]{40}$")
var canvasSource = operation_setting.ChannelAffinityKeySource{Type: "gjson", Path: "prompt_cache_key"}
var canvasRule = operation_setting.ChannelAffinityRule{
	Name: "canvas gpt", ModelRegex: []string{"^gpt-"}, IncludeRuleName: true, IncludeUsingGroup: true, IncludeModelName: true,
	KeySources: []operation_setting.ChannelAffinityKeySource{canvasSource},
	TTLSeconds: 900, SessionMode: "prefer",
	ParamOverrideTemplate: map[string]any{"operations": []map[string]any{
		{"mode": "pass_headers", "value": []string{"Session-Id"}, "keep_origin": true},
	}},
}

func CanvasSoftCacheVersion() int {
	cfg := operation_setting.GetChannelAffinitySetting()
	if cfg == nil || !cfg.Enabled || cfg.SessionMode == "off" {
		return 0
	}
	return 1
}

func canvasRules(c *gin.Context, model, path string, rules []operation_setting.ChannelAffinityRule) ([]operation_setting.ChannelAffinityRule, string, *string) {
	if c == nil || !strings.HasPrefix(model, "gpt-") || strings.HasPrefix(model, "gpt-image") ||
		(path != "/v1/responses" && path != "/v1/chat/completions") {
		return rules, "", nil
	}
	key := extractChannelAffinityValue(c, canvasSource)
	if match := canvasHint.FindStringSubmatch(key); match != nil {
		// Do not fall through to a strict Codex rule when the global policy is off.
		if CanvasSoftCacheVersion() == 0 {
			return nil, "", nil
		}
		// A bridge may preserve the signed JSON but discard optional headers.
		// Recreate only the same opaque session value, never forward arbitrary
		// session content or mutate the signed body.
		hex := key[len(key)-40:]
		if id, err := uuid.Parse(hex[:32]); err == nil {
			id[6] = (id[6] & 15) | 0x40
			id[8] = (id[8] & 63) | 0x80
			c.Request.Header.Set("Session-Id", id.String())
		}
		return []operation_setting.ChannelAffinityRule{canvasRule}, match[1], &key
	}
	return rules, "", &key
}

func canvasPrincipal(c *gin.Context, hint string) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%d/%d/%s/%s", c.GetInt("id"), c.GetInt("token_id"), c.Request.URL.Path, hint)))
}

type CanvasCacheSample struct {
	Model       string `json:"model"`
	Channel     int    `json:"channel"`
	Kind        string `json:"kind"`
	Requests    int64  `json:"requests"`
	LowCoverage int64  `json:"low_coverage_hits"`
	Hits        int64  `json:"hits"`
	Input       int64  `json:"input_tokens"`
	Cached      int64  `json:"cached_tokens"`
	Alerts      int64  `json:"alerts"`
	Since       int64  `json:"since"`
}
type missSequence struct {
	at    int64
	count int
}
type canvasCounters struct {
	sync.Mutex
	since   int64
	samples map[string]CanvasCacheSample
	misses  map[string]missSequence
	cold    map[string]canvasColdRun
}

var canvasStats canvasCounters

// Aggregates are process-local. No prompt, user ID or cache key in admin output.
func (m *canvasCounters) record(now int64, meta channelAffinityMeta, channel int, usage *dto.Usage) bool {
	input := int64(usagePromptTokens(usage))
	if input <= 0 || channel <= 0 || meta.CanvasKind == "" {
		return false
	}
	hit, cached, other := usageCacheSignals(usage)
	group := fmt.Sprintf("%s/%d/%s", meta.ModelName, channel, meta.CanvasKind)
	scope := group + "/" + meta.CacheKey
	m.Lock()
	defer m.Unlock()
	if m.samples == nil || now-m.since >= 86400 {
		m.since = now
		m.samples = make(map[string]CanvasCacheSample)
		m.misses = make(map[string]missSequence)
		m.cold = make(map[string]canvasColdRun)
	}
	sample, ok := m.samples[group]
	if !ok {
		if len(m.samples) >= 512 {
			return false
		}
		sample = CanvasCacheSample{Model: meta.ModelName, Channel: channel, Kind: meta.CanvasKind, Since: now}
	}
	sample.Requests++
	sample.Input += input
	sample.Cached += min(input, max(cached, other))
	m.trackCold(now, meta, channel, input, hit)
	warn := false
	if hit {
		sample.Hits++
		if input >= 8192 && max(cached, other) < input/4 {
			sample.LowCoverage++
		}
		delete(m.misses, scope)
	} else if input >= 4096 {
		miss := m.misses[scope]
		if now-miss.at > 600 {
			miss = missSequence{}
		}
		if len(m.misses) >= 8192 && miss.count == 0 {
			for key := range m.misses {
				delete(m.misses, key)
				break
			}
		}
		miss.at = now
		miss.count++
		if miss.count == 5 {
			sample.Alerts++
			warn = true
		}
		m.misses[scope] = miss
	} else {
		delete(m.misses, scope)
	}
	m.samples[group] = sample
	return warn
}
func (m *canvasCounters) snapshot() []CanvasCacheSample {
	m.Lock()
	defer m.Unlock()
	out := make([]CanvasCacheSample, 0, len(m.samples))
	for _, sample := range m.samples {
		out = append(out, sample)
	}
	return out
}
func observeCanvasCache(c *gin.Context, usage *dto.Usage) {
	meta, ok := getChannelAffinityMeta(c)
	if !ok || meta.CanvasKind == "" || usage == nil {
		return
	}
	ch := c.GetInt("channel_id")
	if canvasStats.record(time.Now().Unix(), meta, ch, usage) {
		logger.LogWarn(c, common.LogText("Canvas GPT cache: five consecutive long input misses, model=%s channel=%d kind=%s", meta.ModelName, ch, meta.CanvasKind))
	}
}
