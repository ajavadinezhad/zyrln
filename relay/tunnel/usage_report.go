package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"zyrln/relay/core"
)

// ErrUsageUnsupported means the Apps Script deployment predates the shared
// usage counter (it forwarded the op to the exit, which rejected it).
var ErrUsageUnsupported = errors.New("apps script does not support shared usage")

// AccountUsage is the account-wide Apps Script usage kept by the script.
type AccountUsage struct {
	Requests int64
	Bytes    int64
	// Since is when Google's 24-hour quota window began (zero if no traffic yet).
	Since time.Time
}

// ReportUsage adds requests/bytes to the shared total kept by the Apps Script
// deployment and returns the new total. Apps Script answers without a URL
// fetch, so this does not spend URL Fetch quota.
func (c *TunnelClient) ReportUsage(ctx context.Context, requests, bytes int64) (AccountUsage, error) {
	if c == nil || len(c.appScriptURLs) == 0 {
		return AccountUsage{}, fmt.Errorf("no Apps Script URLs configured")
	}
	payload, err := json.Marshal(TunnelEnvelope{
		Key: c.authKey,
		Req: TunnelRequest{Op: TunnelOpUsage, Count: requests, Bytes: bytes},
	})
	if err != nil {
		return AccountUsage{}, err
	}
	idx := int(core.ActiveURLIdxLoad()) % len(c.appScriptURLs)
	if idx < 0 {
		idx = 0
	}
	raw, err := core.AppsScriptRoundTrip(ctx, c.httpClient(), c.appScriptURLs[idx], c.frontDomain, string(payload), c.pingTimeout())
	if err != nil {
		return AccountUsage{}, err
	}
	return parseUsageResponse(raw)
}

func parseUsageResponse(raw []byte) (AccountUsage, error) {
	var resp TunnelResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return AccountUsage{}, fmt.Errorf("invalid usage JSON: %w", err)
	}
	if !resp.OK {
		if strings.Contains(strings.ToLower(resp.Error), "bad request") {
			return AccountUsage{}, ErrUsageUnsupported
		}
		if resp.Error == "" {
			resp.Error = "usage report failed"
		}
		return AccountUsage{}, fmt.Errorf("%s", resp.Error)
	}
	u := AccountUsage{Requests: resp.Count, Bytes: resp.Bytes}
	if resp.Since > 0 {
		u.Since = time.UnixMilli(resp.Since)
	}
	return u, nil
}

// UsageReporter periodically sends this process's new Apps Script traffic to
// the deployment and keeps the latest account-wide total.
type UsageReporter struct {
	report   func(ctx context.Context, requests, bytes int64) (AccountUsage, error)
	snapshot func() (requests, bytes int64)

	mu           sync.Mutex
	sentRequests int64
	sentBytes    int64
	latest       AccountUsage
	latestAt     time.Time
	unsupported  bool
}

// NewUsageReporter builds a reporter. snapshot returns the process's
// cumulative counters; report sends a delta and returns the shared total.
// Traffic from before reporting started (for example warmup) is included in
// the first report.
func NewUsageReporter(snapshot func() (int64, int64), report func(context.Context, int64, int64) (AccountUsage, error)) *UsageReporter {
	return NewUsageReporterFrom(0, 0, snapshot, report)
}

// NewUsageReporterFrom is NewUsageReporter for counters of which the first
// sentRequests/sentBytes were already reported by an earlier reporter.
func NewUsageReporterFrom(sentRequests, sentBytes int64, snapshot func() (int64, int64), report func(context.Context, int64, int64) (AccountUsage, error)) *UsageReporter {
	return &UsageReporter{snapshot: snapshot, report: report, sentRequests: sentRequests, sentBytes: sentBytes}
}

// Sent returns the counter values already reported.
func (r *UsageReporter) Sent() (requests, bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sentRequests, r.sentBytes
}

// Flush sends any unreported traffic and refreshes the account total.
func (r *UsageReporter) Flush(ctx context.Context) error {
	r.mu.Lock()
	if r.unsupported {
		r.mu.Unlock()
		return ErrUsageUnsupported
	}
	reqs, bytes := r.snapshot()
	dReq, dBytes := reqs-r.sentRequests, bytes-r.sentBytes
	if dReq < 0 || dBytes < 0 {
		// Counters were reset; start over from the current values.
		dReq, dBytes = reqs, bytes
	}
	r.mu.Unlock()

	total, err := r.report(ctx, dReq, dBytes)

	r.mu.Lock()
	defer r.mu.Unlock()
	if errors.Is(err, ErrUsageUnsupported) {
		r.unsupported = true
		return err
	}
	if err != nil {
		return err
	}
	r.sentRequests, r.sentBytes = reqs, bytes
	r.latest = total
	r.latestAt = time.Now()
	return nil
}

// Latest returns the last account total and when it was received.
func (r *UsageReporter) Latest() (AccountUsage, time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.latest, r.latestAt
}

// Run flushes after firstDelay and then every interval until ctx is done.
// It makes no final flush: the network path may already be going away when
// the proxy stops, and unsent traffic is included in the next session's report.
func (r *UsageReporter) Run(ctx context.Context, firstDelay, interval time.Duration) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(firstDelay):
		if err := r.Flush(ctx); errors.Is(err, ErrUsageUnsupported) {
			return
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.Flush(ctx); errors.Is(err, ErrUsageUnsupported) {
				return
			}
		}
	}
}
