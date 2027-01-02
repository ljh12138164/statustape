package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"statustape/internal/config"
	"statustape/internal/db"
	"statustape/internal/model"
)

func TestBadgeSVGAndProbeJitter(t *testing.T) {
	store := db.NewMemStore()
	_ = store.SyncServices(context.Background(), []config.ServiceConfig{
		{
			Slug:        "openai",
			Name:        "OpenAI",
			Category:    "ai",
			OfficialURL: "https://status.openai.com",
			Enabled:     true,
		},
	})
	now := time.Now().UTC()
	_, err := store.RecordPollSuccess(context.Background(), "openai", &model.PollResult{
		OverallStatus:     model.StatusOperational,
		StatusDescription: "All Systems Operational",
		HTTPStatus:        200,
		UsedRelayFallback: true,
	}, 120, now)
	if err != nil {
		t.Fatalf("record poll: %v", err)
	}

	srv := New(&config.Config{CORSAllowOrigin: "*", PublicSiteURL: "https://status.ljhboard.cn"}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// 1. Default status badge
	req := httptest.NewRequest(http.MethodGet, "/badge/openai.svg", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "OpenAI") || !strings.Contains(body, "operational") || !strings.Contains(body, "#16a34a") {
		t.Fatalf("unexpected badge body: %s", body)
	}

	// 2. Uptime30d metric + XSS escaping in custom label
	req2 := httptest.NewRequest(http.MethodGet, "/badge/openai.svg?metric=uptime30d&label=%3Cscript%3E&style=flat-square", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec2.Code)
	}
	b2 := rec2.Body.String()
	if strings.Contains(b2, "<script>") || !strings.Contains(b2, "&lt;script&gt;") || !strings.Contains(b2, "100.00% (30d)") {
		t.Fatalf("unexpected escaped badge body: %s", b2)
	}

	// 3. Unknown slug returns 404 SVG
	req3 := httptest.NewRequest(http.MethodGet, "/badge/nonexistent.svg", nil)
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec3.Code)
	}

	// 4. ProbeJitter should be true after recent relay fallback while operational
	detail, err := store.GetServiceDetail(context.Background(), "openai", 30, 10)
	if err != nil {
		t.Fatalf("get detail: %v", err)
	}
	if !detail.Service.ProbeJitter {
		t.Fatalf("expected ProbeJitter=true after recent relay fallback")
	}
}
