package appscript

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRecordUsage_CountsTrafficAndSkipsPings(t *testing.T) {
	ResetUsage()
	defer ResetUsage()

	recordUsage(`{"k":"x","t":{"op":"ping","id":""}}`, 11)
	recordUsage(`{"k":"x","tb":[{"op":"tx","id":"a","data":"aGk="}]}`, 40)

	got := UsageSnapshot()
	if got.Requests != 1 {
		t.Fatalf("requests = %d, want 1 (ping excluded)", got.Requests)
	}
	wantSent := int64(len(`{"k":"x","t":{"op":"ping","id":""}}`) + len(`{"k":"x","tb":[{"op":"tx","id":"a","data":"aGk="}]}`))
	if got.BytesSent != wantSent {
		t.Fatalf("bytes sent = %d, want %d", got.BytesSent, wantSent)
	}
	if got.BytesReceived != 51 {
		t.Fatalf("bytes received = %d, want 51", got.BytesReceived)
	}
}

func TestIsPingPayload_LargePayloadIsNotPing(t *testing.T) {
	big := make([]byte, 600)
	for i := range big {
		big[i] = 'a'
	}
	if isPingPayload(`{"op":"ping",` + string(big) + `}`) {
		t.Fatal("large payload must not be treated as a ping")
	}
}

func TestAppsScriptRoundTrip_RecordsUsage(t *testing.T) {
	ResetUsage()
	defer ResetUsage()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := srv.Client()
	url := srv.URL + "/macros/s/test/exec"
	payload := `{"k":"x","m":"GET","u":"https://example.com"}`
	if _, err := appsScriptRoundTrip(context.Background(), client, url, srv.Listener.Addr().String(), payload, 5*time.Second); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	got := UsageSnapshot()
	if got.Requests != 1 || got.BytesSent != int64(len(payload)) || got.BytesReceived != int64(len(`{"ok":true}`)) {
		t.Fatalf("usage = %+v", got)
	}
}
