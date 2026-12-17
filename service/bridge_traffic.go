package service

import (
	"context"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// The public interface counts both directions, including non-bridge services.
// Only the coarse admission level is disclosed to clients.
type BridgeTraffic struct {
	At         int64 `json:"at"`
	Used       int64 `json:"used"`
	Projection int64 `json:"projection"`
	Level      int   `json:"level"`
}

func (b BridgeTraffic) valid(now int64) bool {
	return b.At >= now-180 && b.At <= now+15 && b.Used >= 0 && b.Projection >= 0 && b.Level >= 0 && b.Level <= 5
}

var trafficCache struct {
	sync.Mutex
	next time.Time
	last BridgeTraffic
}

// A cold fetch never blocks an API request. Stale telemetry may tighten
// admission but cannot silently lift a previous restriction.
func CurrentBridgeTraffic() BridgeTraffic {
	if os.Getenv("OPICS_TRAFFIC_BUDGET") != "1" {
		return BridgeTraffic{}
	}
	now := time.Now()
	trafficCache.Lock()
	defer trafficCache.Unlock()
	if !now.Before(trafficCache.next) {
		trafficCache.next = now.Add(time.Minute)
		go refreshBridgeTraffic()
	}
	return trafficCache.last.conservative(now.Unix())
}

func (b BridgeTraffic) conservative(now int64) BridgeTraffic {
	if !b.valid(now) {
		b.Level = max(1, b.Level)
	}
	return b
}

func refreshBridgeTraffic() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	response, err := bridgeGatewayRequest(ctx, http.MethodGet, "/internal/transfer/budget", nil)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1025))
	var b BridgeTraffic
	b.Level = -1
	if err != nil || len(body) > 1024 || common.Unmarshal(body, &b) != nil || !b.valid(time.Now().Unix()) {
		return
	}
	trafficCache.Lock()
	defer trafficCache.Unlock()
	if b.At >= trafficCache.last.At {
		if trafficCache.last.At == 0 || trafficCache.last.Level != b.Level {
			common.SysLog(common.LogText("Bridge file admission level %d, rolling bytes %d", b.Level, b.Used))
		}
		trafficCache.last = b
	}
}
