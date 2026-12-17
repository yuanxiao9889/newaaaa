package service

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistrationBurstWindows(t *testing.T) {
	base := time.Unix(1700000000, 0)
	var m signupMonitor
	add := func(minutes, id int, ip string) (signupSummary, string) {
		now := base.Add(time.Duration(minutes) * time.Minute)
		counts, rule, degraded := m.observe(now, signupSample{now.UnixMilli(), signupMember(ip, "fixture@Example.org", id)}, nil, RegistrationRiskRules())
		require.False(t, degraded)
		return counts, rule
	}
	for i, addr := range []string{"192.0.2.1", "::ffff:192.0.2.1", "192.0.2.1", "192.0.2.1", "192.0.2.2"} {
		counts, rule := add(i, i+1, addr)
		assert.Equal(t, []string{"", "", "same_source", "", "multiple_sources"}[i], rule)
		assert.Equal(t, i+1, counts.sameDomain)
	}
	c, rule := add(14, 6, "192.0.2.3")
	assert.Equal(t, "hourly_volume", rule)
	assert.Equal(t, 1, c.recent, "The short window excludes its left endpoint")
	c, rule = add(60, 7, "")
	assert.Equal(t, 6, c.hour)
	assert.Equal(t, 0, c.sameSource)
	assert.Equal(t, "hourly_volume", rule, "A sustained increase can be reported again after cooldown")
	c, rule = add(120, 8, "")
	assert.Equal(t, 1, c.hour)
	assert.Empty(t, rule)
}

func TestRegistrationRiskCustomCooldown(t *testing.T) {
	var m signupMonitor
	now := time.Now()
	rules := RegistrationRules{SameSource: 2, MultipleSources: 7, Hourly: 8, Cooldown: 2}
	for i, want := range []string{"", "same_source", "", "same_source"} {
		at := now.Add(time.Duration(i) * time.Minute)
		_, rule, _ := m.observe(at, signupSample{at.UnixMilli(), signupMember("192.0.2.1", "a@example.org", i+1)}, nil, rules)
		assert.Equal(t, want, rule)
	}
}
func TestRegistrationBurstBoundedHistory(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	now := time.Now()
	var m signupMonitor
	rows := make([]*redis.Z, signupSampleLimit)
	for i := range rows {
		e := signupSample{now.UnixMilli() - int64(signupSampleLimit-i), signupMember("192.0.2.1", "", i+1)}
		m.history = append(m.history, e)
		rows[i] = &redis.Z{Score: float64(e.at), Member: e.member}
	}
	require.NoError(t, client.ZAdd(t.Context(), signupCacheKey, rows...).Err())
	sample := signupSample{now.UnixMilli(), signupMember("192.0.2.2", "", signupSampleLimit+1)}
	c, _, degraded := m.observe(now, sample, client, RegistrationRiskRules())
	require.False(t, degraded)
	assert.Len(t, m.history, signupSampleLimit)
	assert.Equal(t, signupSampleLimit, c.hour)
	assert.Equal(t, 2, c.sources)
	// The sorted-set cutoff must work even if the key never goes idle.
	later := now.Add(time.Hour)
	c, rule, degraded := m.observe(later, signupSample{later.UnixMilli(), signupMember("192.0.2.3", "", signupSampleLimit+2)}, client, RegistrationRiskRules())
	require.False(t, degraded)
	assert.Equal(t, 1, c.hour)
	assert.Empty(t, rule)
}

func TestRegistrationBurstSourcePrivacy(t *testing.T) {
	now := time.Now()
	var m signupMonitor
	for i, ip := range []string{"2001:db8::1", "2001:db8::2", "2001:db8::3"} {
		member := signupMember(ip, "person@sample.invalid", i+1)
		assert.NotContains(t, member, "2001:")
		assert.NotContains(t, member, "sample.invalid")
		assert.NotContains(t, member, "person")
		c, rule, _ := m.observe(now, signupSample{now.UnixMilli(), member}, nil, RegistrationRiskRules())
		if i == 2 {
			assert.Equal(t, "same_source", rule)
			assert.Equal(t, 1, c.sources)
		}
	}
	// Shared email providers by themselves do not indicate suspicious activity.
	var ordinary signupMonitor
	for i := range 4 {
		ip := "192.0.2." + strconv.Itoa(i+1)
		_, rule, _ := ordinary.observe(now, signupSample{now.UnixMilli(), signupMember(ip, "a@example.org", i+1)}, nil, RegistrationRiskRules())
		assert.Empty(t, rule)
	}
}

func TestRegistrationBurstSharedWindow(t *testing.T) {
	s := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: s.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	now := time.Now()
	var wg sync.WaitGroup
	var alerts atomic.Int32
	for i := range 4 {
		wg.Go(func() {
			var replica signupMonitor
			event := signupSample{now.UnixMilli(), signupMember("192.0.2.1", "x@example.org", i+1)}
			_, rule, degraded := replica.observe(now, event, client, RegistrationRiskRules())
			assert.False(t, degraded)
			if rule != "" {
				assert.Equal(t, "same_source", rule)
				alerts.Add(1)
			}
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1), alerts.Load())
	assert.NotContains(t, strings.Join(s.Keys(), ","), "192.0.2.1")
	s.FastForward(time.Hour)
	assert.Empty(t, s.Keys())
	var m signupMonitor
	for i := range 3 {
		if i == 2 {
			require.NoError(t, client.Close())
		}
		c, rule, degraded := m.observe(now, signupSample{now.UnixMilli(), signupMember("192.0.2.3", "", i+1)}, client, RegistrationRiskRules())
		assert.Equal(t, i+1, c.hour)
		if i == 2 {
			assert.True(t, degraded)
			assert.Equal(t, "same_source", rule)
			assert.Zero(t, c.sameDomain)
		}
	}
}
