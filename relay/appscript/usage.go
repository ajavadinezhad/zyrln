package appscript

import (
	"strings"
	"sync/atomic"
)

// Usage counts traffic sent through Google Apps Script since the last reset.
// Requests counts Apps Script executions that carried user traffic; health
// pings are excluded so idle keepalives do not inflate the number.
type Usage struct {
	Requests      int64 `json:"requests"`
	BytesSent     int64 `json:"bytes_sent"`
	BytesReceived int64 `json:"bytes_received"`
}

var (
	usageRequests atomic.Int64
	usageSent     atomic.Int64
	usageReceived atomic.Int64
)

// UsageSnapshot returns the counters accumulated since the last ResetUsage.
func UsageSnapshot() Usage {
	return Usage{
		Requests:      usageRequests.Load(),
		BytesSent:     usageSent.Load(),
		BytesReceived: usageReceived.Load(),
	}
}

// ResetUsage clears all usage counters.
func ResetUsage() {
	usageRequests.Store(0)
	usageSent.Store(0)
	usageReceived.Store(0)
}

// recordUsage adds one completed Apps Script round trip to the counters.
func recordUsage(payload string, received int) {
	if !isPingPayload(payload) {
		usageRequests.Add(1)
	}
	usageSent.Add(int64(len(payload)))
	usageReceived.Add(int64(received))
}

// isPingPayload reports whether payload is a small health-check or usage
// report request. Apps Script answers both without a URL fetch.
func isPingPayload(payload string) bool {
	if len(payload) > 512 {
		return false
	}
	for _, op := range []string{"ping", "usage"} {
		if strings.Contains(payload, `"op":"`+op+`"`) || strings.Contains(payload, `"op": "`+op+`"`) {
			return true
		}
	}
	return false
}
