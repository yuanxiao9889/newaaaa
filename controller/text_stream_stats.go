package controller

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// One sample per finished text request, regardless of attempts. These are
// per-process transport diagnostics, separate from billing and channel health.
type textStreamCounters struct {
	Total                 int64 `json:"total"`
	Completed             int64 `json:"completed"`
	CanceledBeforeData    int64 `json:"canceled_before_data"`
	DisconnectedAfterData int64 `json:"disconnected_after_data"`
	Failed                int64 `json:"failed"`
	Retried               int64 `json:"retried"`
	Recovered             int64 `json:"recovered"`
	FirstDataSamples      int64 `json:"first_data_samples"`
	firstDataTotalMS      int64
}

type textStreamWindow struct {
	mu      sync.Mutex
	buckets [60]struct {
		minute int64
		textStreamCounters
	}
}

var textStreamHistory textStreamWindow

func recordTextStreamResult(c *gin.Context, info *relaycommon.RelayInfo, apiErr *types.NewAPIError) {
	status := info.StreamStatus.OutcomeSnapshot()
	// The client may deliberately cap output. Responses returns "incomplete"
	// at that limit, which still represents a successful delivery. Reuse the
	// protocol classifier so a truncated stream cannot masquerade as one.
	completed := apiErr == nil && !status.HasErrors && info.StreamStatus.IsNormalEnd() &&
		perfmetrics.ClassifyRelayOutcome(c.Request.Context(), info, nil) == perfmetrics.OutcomeSuccess
	// A heartbeat may have committed 200 even when the stream later failed.
	if !completed {
		common.SetContextKey(c, constant.ContextKeyTextStreamFailed, true)
	}
	disconnected := status.EndReason == relaycommon.StreamEndReasonClientGone ||
		status.EndReason == relaycommon.StreamEndReasonPingFail ||
		errors.Is(c.Request.Context().Err(), context.Canceled) ||
		(apiErr != nil && apiErr.GetErrorCode() == types.ErrorCodeClientRequestCanceled)
	// FirstResponseTime is populated by the scanner for upstream data only.
	first := time.Duration(-1)
	if info.HasSendResponse() && !info.StartTime.IsZero() {
		first = info.FirstResponseTime.Sub(info.StartTime)
	}
	textStreamHistory.record(time.Now(), completed, disconnected, len(c.GetStringSlice("use_channel")) > 1, first)
}

func (w *textStreamWindow) record(now time.Time, completed, disconnected, retried bool, first time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	minute := now.Unix() / 60
	b := &w.buckets[minute%int64(len(w.buckets))]
	if b.minute != minute {
		b.minute = minute
		b.textStreamCounters = textStreamCounters{}
	}
	b.Total++
	switch {
	case completed:
		b.Completed++
	case disconnected && first < 0:
		b.CanceledBeforeData++
	case disconnected:
		b.DisconnectedAfterData++
	default:
		b.Failed++
	}
	if retried {
		b.Retried++
		if completed {
			b.Recovered++
		}
	}
	if first >= 0 {
		b.FirstDataSamples++
		b.firstDataTotalMS += first.Milliseconds()
	}
}

type textStreamSummary struct {
	textStreamCounters
	AvgFirstDataMS int64 `json:"avg_first_data_ms"`
}

func (w *textStreamWindow) summary(now time.Time) textStreamSummary {
	w.mu.Lock()
	defer w.mu.Unlock()
	minute := now.Unix() / 60
	var s textStreamSummary
	for _, b := range w.buckets {
		if b.minute > minute || minute-b.minute >= int64(len(w.buckets)) {
			continue
		}
		s.Total += b.Total
		s.Completed += b.Completed
		s.CanceledBeforeData += b.CanceledBeforeData
		s.DisconnectedAfterData += b.DisconnectedAfterData
		s.Failed += b.Failed
		s.Retried += b.Retried
		s.Recovered += b.Recovered
		s.FirstDataSamples += b.FirstDataSamples
		s.firstDataTotalMS += b.firstDataTotalMS
	}
	if s.FirstDataSamples > 0 {
		s.AvgFirstDataMS = s.firstDataTotalMS / s.FirstDataSamples
	}
	return s
}
