package service

import (
	"crypto/sha256"
	"math/rand/v2"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// Conservative similarity check, not an identity or proof of token equivalence.
// Compare serialized inputs (including role boundaries) and the system/tool
// definitions. Never retain prompt bytes. Skip large media and disk bodies.
func canvasPrefixDigest(c *gin.Context, kind string) [32]byte {
	const prefixBytes = 16384
	var digest [32]byte
	if kind == "" {
		return digest
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil || storage.Size() < prefixBytes || storage.Size() > 1<<20 || storage.IsDisk() {
		return digest
	}
	data, err := storage.Bytes()
	if err != nil {
		return digest
	}
	field := "input"
	if c.Request.URL.Path == "/v1/chat/completions" {
		field = "messages"
	}
	raw := ojson.GetBytes(data, field).Raw
	if len(raw) < prefixBytes {
		return digest
	}
	h := sha256.New()
	for _, k := range []string{"instructions", "tools", "tool_choice", "text", "response_format"} {
		h.Write([]byte(ojson.GetBytes(data, k).Raw))
		h.Write([]byte{0})
	}
	h.Write([]byte(raw[:prefixBytes]))
	h.Sum(digest[:0])
	return digest
}

type canvasColdRun struct {
	prefix          [32]byte
	channel, misses int
	since, cooldown int64
}

// Called under canvasCounters.Mutex, once at final usage accounting. A cold
// sequence can only affect a subsequent request, never trigger a model call.
func (m *canvasCounters) trackCold(now int64, meta channelAffinityMeta, channel int, input int64, hit bool) {
	key := meta.CacheKey
	if key == "" {
		return
	}
	run := m.cold[key]
	if run.cooldown > now {
		return
	}
	if hit || input < 8192 || meta.CanvasPrefix == ([32]byte{}) {
		delete(m.cold, key)
		return
	}
	if run.channel != channel || run.prefix != meta.CanvasPrefix || now-run.since >= 600 {
		if len(m.cold) >= 8192 && run.channel == 0 {
			for k, v := range m.cold {
				if now >= v.cooldown && now-v.since >= 600 {
					delete(m.cold, k)
					break
				}
			}
			if len(m.cold) >= 8192 {
				return
			}
		}
		run = canvasColdRun{prefix: meta.CanvasPrefix, channel: channel, since: now}
	}
	run.misses++
	m.cold[key] = run
}

func (m *canvasCounters) claimPeer(now int64, meta channelAffinityMeta, channel int) bool {
	m.Lock()
	defer m.Unlock()
	run := m.cold[meta.CacheKey]
	if run.misses < 5 || run.channel != channel || run.prefix != meta.CanvasPrefix || now-run.since >= 600 || now < run.cooldown {
		return false
	}
	run.misses = 0
	run.cooldown = now + 600
	m.cold[meta.CacheKey] = run
	return true
}

// Invoked only on the first attempt after pins and ordinary affinity checks.
// Keep priority, weight, provider type, group and constraints. Never intervene
// in managed automatic failover or change routing on lookup errors.
func canvasCachePeer(c *gin.Context, preferred *model.Channel, group, name string, filters []dto.ChannelFilter) *model.Channel {
	meta, ok := getChannelAffinityMeta(c)
	if !ok || meta.CanvasKind == "" || meta.SkipRetry || RequestPolicy(c).SessionMode != "prefer" {
		return preferred
	}
	cfg := operation_setting.GetChannelAffinitySetting()
	if cfg == nil || !cfg.SwitchOnSuccess || !canvasStats.claimPeer(time.Now().Unix(), meta, preferred.Id) {
		return preferred
	}
	candidates, err := model.GetSatisfiedChannels(group, name, filters)
	if err != nil {
		return preferred
	}
	var peer *model.Channel
	peers := 0
	for _, ch := range candidates {
		var settings kitdto.ChannelOtherSettings
		if ch.OtherSettings != "" && common.UnmarshalJsonStr(ch.OtherSettings, &settings) != nil {
			return preferred
		}
		if ch.GetPriority() > preferred.GetPriority() || settings.AutoSwitchEnabled {
			return preferred
		}
		if ch.Id == preferred.Id || ch.GetPriority() != preferred.GetPriority() || ch.GetWeight() != preferred.GetWeight() || ch.Type != preferred.Type {
			continue
		}
		if !model.IsChannelEnabledForGroupModel(group, name, ch.Id) {
			continue
		}
		peers++
		if rand.IntN(peers) == 0 {
			peer = ch
		}
	}
	if peer == nil {
		return preferred
	}
	c.Set("canvas_cache_cold_peer", true)
	return peer
}
