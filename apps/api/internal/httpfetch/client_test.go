package httpfetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDirectFallbackToRelay(t *testing.T) {
	directCalls := 0
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directCalls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer directSrv.Close()

	relayCalls := 0
	relayStatus := http.StatusOK
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relayCalls++
		if r.Header.Get("X-Relay-Secret") != "sec" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(relayStatus)
		_, _ = w.Write([]byte(`{"via":"relay"}`))
	}))
	defer relaySrv.Close()

	client := NewWithHTTPClient(directSrv.Client(), RelayConfig{
		CFRelayURL:    relaySrv.URL,
		CFRelaySecret: "sec",
	})

	// 1. Direct success never hits relay.
	resp, err := client.Get(context.Background(), directSrv.URL, "direct")
	if err != nil || resp.ViaRelay != "direct" || relayCalls != 0 {
		t.Fatalf("expected direct success without relay, got resp=%+v err=%v relayCalls=%d", resp, err, relayCalls)
	}

	// 2. Direct failure falls back to relay when relay returns 200.
	closedSrv := httptest.NewServer(http.NotFoundHandler())
	closedURL := closedSrv.URL
	closedSrv.Close()

	resp, err = client.Get(context.Background(), closedURL, "direct")
	if err != nil || resp.ViaRelay != "cf_worker_fallback" || string(resp.Body) != `{"via":"relay"}` {
		t.Fatalf("expected relay fallback success, got resp=%+v err=%v", resp, err)
	}

	// 3. Relay 403 does not mask original direct error.
	relayStatus = http.StatusForbidden
	_, err = client.Get(context.Background(), closedURL, "direct")
	if err == nil || !strings.Contains(err.Error(), "(direct)") {
		t.Fatalf("expected original direct error when relay returns 403, got %v", err)
	}
}
