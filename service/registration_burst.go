package service

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/go-redis/redis/v8"
)

const (
	signupWindow      = 10 * time.Minute
	signupRetention   = time.Hour
	signupSampleLimit = 256
	signupCacheKey    = "auth:signup-burst:v1"
)

type signupSample struct {
	at     int64
	member string
}

type signupSummary struct {
	hour, recent, sources, sameSource, sameDomain int
}

// Process-local history stays warm even when Redis is healthy. Only the
// short-lived shared window is used for decisions while it is available.
type signupMonitor struct {
	mu      sync.Mutex
	history []signupSample
	last    map[string]time.Time
}

var registrations signupMonitor

func signupMember(ip, email string, userID int) string {
	tag := func(field, value string) string {
		return common.HmacSha256("signup-burst:"+field+":"+value, common.CryptoSecret)[:24]
	}
	var source, domain string
	if addr, err := netip.ParseAddr(ip); err == nil {
		addr = addr.Unmap()
		network := addr.String()
		if addr.Is6() {
			network = netip.PrefixFrom(addr, 64).Masked().String()
		}
		source = tag("source", network)
	}
	if _, host, ok := strings.Cut(strings.TrimSpace(email), "@"); ok && host != "" {
		domain = tag("domain", strings.ToLower(host))
	}
	return source + ":" + domain + ":" + tag("account", strconv.Itoa(userID))
}

func summarizeSignups(samples []signupSample, current signupSample) signupSummary {
	source, rest, _ := strings.Cut(current.member, ":")
	domain, _, _ := strings.Cut(rest, ":")
	seen := make(map[string]struct{})
	counts := signupSummary{hour: len(samples)}
	for _, sample := range samples {
		if sample.at <= current.at-signupWindow.Milliseconds() {
			continue
		}
		counts.recent++
		network, tail, _ := strings.Cut(sample.member, ":")
		host, _, _ := strings.Cut(tail, ":")
		if network != "" {
			seen[network] = struct{}{}
			if network == source {
				counts.sameSource++
			}
		}
		if domain != "" && domain == host {
			counts.sameDomain++
		}
	}
	counts.sources = len(seen)
	return counts
}

// A common email provider or a shared office network does not prove abuse.
// Keep the signals advisory and distinguish a slow rise from a short burst.
func (s signupSummary) rule(rules RegistrationRules) string {
	switch {
	case s.recent >= rules.MultipleSources && s.sources >= 2:
		return "multiple_sources"
	case s.sameSource >= rules.SameSource:
		return "same_source"
	case s.hour >= rules.Hourly:
		return "hourly_volume"
	}
	return ""
}

func (m *signupMonitor) localWindow(sample signupSample) []signupSample {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = slices.DeleteFunc(m.history, func(old signupSample) bool {
		return old.at <= sample.at-signupRetention.Milliseconds()
	})
	if len(m.history) >= signupSampleLimit {
		m.history = slices.Delete(m.history, 0, 1)
	}
	m.history = append(m.history, sample)
	return slices.Clone(m.history)
}

func sharedSignupWindow(ctx context.Context, client *redis.Client, sample signupSample) ([]signupSample, error) {
	// One bounded atomic snapshot across all replicas and both signup paths.
	pipe := client.TxPipeline()
	defer pipe.Close()
	pipe.ZRemRangeByScore(ctx, signupCacheKey, "-inf", strconv.FormatInt(sample.at-signupRetention.Milliseconds(), 10))
	pipe.ZAddNX(ctx, signupCacheKey, &redis.Z{Score: float64(sample.at), Member: sample.member})
	pipe.ZRemRangeByRank(ctx, signupCacheKey, 0, -signupSampleLimit-1)
	pipe.Expire(ctx, signupCacheKey, signupRetention)
	rows := pipe.ZRangeWithScores(ctx, signupCacheKey, 0, -1)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	result := make([]signupSample, 0, len(rows.Val()))
	for _, row := range rows.Val() {
		if member, ok := row.Member.(string); ok {
			result = append(result, signupSample{int64(row.Score), member})
		}
	}
	return result, nil
}

func (m *signupMonitor) allowNotice(rule string, now time.Time, cooldown time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last == nil {
		m.last = make(map[string]time.Time)
	}
	if now.Sub(m.last[rule]) < cooldown {
		return false
	}
	m.last[rule] = now
	return true
}

func (m *signupMonitor) observe(now time.Time, sample signupSample, client *redis.Client, rules RegistrationRules) (signupSummary, string, bool) {
	samples := m.localWindow(sample)
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	degraded := false
	if client != nil {
		shared, err := sharedSignupWindow(ctx, client, sample)
		if err == nil {
			samples = shared
		} else {
			degraded = true
		}
	}
	counts := summarizeSignups(samples, sample)
	rule := counts.rule(rules)
	cooldown := time.Duration(rules.Cooldown) * time.Minute
	if rule != "" && !m.allowNotice(rule, now, cooldown) {
		rule = ""
	}
	if rule != "" && client != nil && !degraded {
		ok, err := client.SetNX(ctx, signupCacheKey+":notice:"+rule, "1", cooldown).Result()
		if err != nil {
			degraded = true
		} else if !ok {
			rule = ""
		}
	}
	return counts, rule, degraded
}

// ObserveRegistration never rejects an account, changes its rights or retries registration.
func ObserveRegistration(ip, email string, userID int) {
	now := time.Now()
	var client *redis.Client
	if common.RedisEnabled {
		client = common.RDB
	}
	sample := signupSample{now.UnixMilli(), signupMember(ip, email, userID)}
	rules := RegistrationRiskRules()
	counts, rule, degraded := registrations.observe(now, sample, client, rules)
	if rule != "" {
		recordRegistrationAlert(now, userID, rule, counts, rules)
	}
	if (degraded || (common.RedisEnabled && client == nil)) && registrations.allowNotice("cache", now, signupWindow) {
		logger.LogWarn(nil, common.LogText("Registration monitoring [signup_monitor] shared cache unavailable, using local counts"))
	}
	if rule != "" {
		logger.LogWarn(nil, common.LogText("Registration burst [signup_burst] rule=%s user_id=%d last_10m=%d sources_10m=%d same_source_10m=%d same_domain_10m=%d last_hour=%d capped=%t",
			rule, userID, counts.recent, counts.sources, counts.sameSource, counts.sameDomain, counts.hour, counts.hour == signupSampleLimit))
	}
}
