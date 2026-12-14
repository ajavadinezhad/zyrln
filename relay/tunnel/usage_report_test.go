package tunnel

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestParseUsageResponse(t *testing.T) {
	u, err := parseUsageResponse([]byte(`{"ok":true,"n":12,"b":3400,"since":1700000000000}`))
	if err != nil {
		t.Fatal(err)
	}
	if u.Requests != 12 || u.Bytes != 3400 || !u.Since.Equal(time.UnixMilli(1700000000000)) {
		t.Fatalf("usage = %+v", u)
	}
	if _, err := parseUsageResponse([]byte(`{"e":"bad request"}`)); !errors.Is(err, ErrUsageUnsupported) {
		t.Fatalf("old script error = %v, want ErrUsageUnsupported", err)
	}
	if _, err := parseUsageResponse([]byte(`{"ok":false,"e":"usage busy"}`)); err == nil || errors.Is(err, ErrUsageUnsupported) {
		t.Fatalf("busy error = %v", err)
	}
}

func TestUsageReporter_SendsDeltas(t *testing.T) {
	var reqs, bytes int64
	var sent [][2]int64
	fail := false
	r := NewUsageReporter(
		func() (int64, int64) { return reqs, bytes },
		func(_ context.Context, n, b int64) (AccountUsage, error) {
			if fail {
				return AccountUsage{}, errors.New("network")
			}
			sent = append(sent, [2]int64{n, b})
			return AccountUsage{Requests: 100 + n}, nil
		},
	)
	ctx := context.Background()
	reqs, bytes = 5, 50
	if err := r.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	reqs, bytes = 8, 90
	fail = true
	if err := r.Flush(ctx); err == nil {
		t.Fatal("expected failure")
	}
	fail = false
	reqs, bytes = 9, 100
	if err := r.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	want := [][2]int64{{5, 50}, {4, 50}}
	if len(sent) != 2 || sent[0] != want[0] || sent[1] != want[1] {
		t.Fatalf("sent = %v, want %v (failed delta retried)", sent, want)
	}
	if got, at := r.Latest(); got.Requests != 104 || at.IsZero() {
		t.Fatalf("latest = %+v at %v", got, at)
	}
}

func TestUsageReporter_StopsWhenUnsupported(t *testing.T) {
	calls := 0
	r := NewUsageReporter(
		func() (int64, int64) { return 1, 1 },
		func(context.Context, int64, int64) (AccountUsage, error) {
			calls++
			return AccountUsage{}, ErrUsageUnsupported
		},
	)
	_ = r.Flush(context.Background())
	_ = r.Flush(context.Background())
	if calls != 1 {
		t.Fatalf("report calls = %d, want 1", calls)
	}
}
