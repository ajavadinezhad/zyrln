package mobile

import (
	"context"
	"time"

	"zyrln/relay/core"
	"zyrln/relay/tunnel"
)

const (
	usageFirstReport    = 5 * time.Second
	usageReportInterval = 60 * time.Second
)

var (
	// usageReporter outlives Stop so the last account total stays readable
	// after disconnecting. Guarded by mu.
	usageReporter     *tunnel.UsageReporter
	usageReportCancel context.CancelFunc
	// Process counters already reported, carried across sessions so traffic
	// that was never reported is sent with the next session's first report.
	usageCarryRequests int64
	usageCarryBytes    int64
)

func startUsageReporterLocked() {
	stopUsageReporterLocked()
	tc := tunnel.ActiveTunnelClient()
	if tc == nil {
		return
	}
	snapshot := func() (int64, int64) {
		u := core.UsageSnapshot()
		return u.Requests, u.BytesSent + u.BytesReceived
	}
	r := tunnel.NewUsageReporterFrom(usageCarryRequests, usageCarryBytes, snapshot, tc.ReportUsage)
	ctx, cancel := context.WithCancel(context.Background())
	usageReporter = r
	usageReportCancel = cancel
	go r.Run(ctx, usageFirstReport, usageReportInterval)
}

func stopUsageReporterLocked() {
	if usageReportCancel != nil {
		usageReportCancel()
		usageReportCancel = nil
	}
	if usageReporter != nil {
		usageCarryRequests, usageCarryBytes = usageReporter.Sent()
	}
}

func latestAccountUsage() (tunnel.AccountUsage, time.Time) {
	mu.Lock()
	r := usageReporter
	mu.Unlock()
	if r == nil {
		return tunnel.AccountUsage{}, time.Time{}
	}
	return r.Latest()
}

// AccountUsageRequests returns the shared request total for the Google
// account's Apps Script deployment, as last reported by the script.
// It is meaningful only when AccountUsageUpdatedAt is non-zero.
func AccountUsageRequests() int64 {
	u, _ := latestAccountUsage()
	return u.Requests
}

// AccountUsageBytes returns the shared data total in bytes, as last reported by the script.
func AccountUsageBytes() int64 {
	u, _ := latestAccountUsage()
	return u.Bytes
}

// AccountUsageSince returns when Google's 24-hour quota window began, in Unix
// milliseconds, or 0 when unknown.
func AccountUsageSince() int64 {
	u, _ := latestAccountUsage()
	if u.Since.IsZero() {
		return 0
	}
	return u.Since.UnixMilli()
}

// AccountUsageUpdatedAt returns when the account total was last received, in
// Unix milliseconds, or 0 if the script has not reported one (for example an
// older Apps Script deployment without the shared counter).
func AccountUsageUpdatedAt() int64 {
	_, at := latestAccountUsage()
	if at.IsZero() {
		return 0
	}
	return at.UnixMilli()
}
