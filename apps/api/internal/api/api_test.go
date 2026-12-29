package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"log/slog"

	"statustape/internal/config"
	"statustape/internal/db"
	"statustape/internal/model"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := &config.Config{
		PublicSiteURL:   "https://status.ljhboard.cn",
		CORSAllowOrigin: "*",
		MaxConcurrency:  1,
		GapBetweenJobs:  2 * time.Second,
		Services: []config.ServiceConfig{
			{Slug: "openai", Name: "OpenAI", Category: "ai", OfficialURL: "https://status.openai.com/", Enabled: true},
			{Slug: "github", Name: "GitHub", Category: "dev", OfficialURL: "https://www.githubstatus.com/", Enabled: true},
		},
	}
	store := db.NewMemStore()
	ctx := context.Background()
	_ = store.SyncServices(ctx, cfg.Services)
	now := time.Now().UTC()
	r1 := now.Add(-30 * time.Minute)
	_, _ = store.RecordPollSuccess(ctx, "openai", &model.PollResult{
		OverallStatus:     model.StatusOperational,
		StatusDescription: "All Systems Operational",
		HTTPStatus:        200,
		Components:        []model.Component{{ServiceSlug: "openai", ComponentKey: "api", Name: "API", Status: model.StatusOperational}},
		Incidents: []model.Incident{
			{
				ServiceSlug:     "openai",
				ExternalID:      "inc-1",
				Title:           "Chat Completions elevated 503",
				Impact:          model.ImpactMajor,
				Status:          "resolved",
				StartedAt:       now.Add(-60 * time.Minute),
				ResolvedAt:      &r1,
				DurationMinutes: 30,
				Summary:         "Resolved after capacity scaling.",
				IsIndexable:     true,
			},
			{
				ServiceSlug:     "openai",
				ExternalID:      "inc-thin",
				Title:           "Brief 1m check",
				Impact:          model.ImpactNone,
				Status:          "resolved",
				StartedAt:       now.Add(-10 * time.Minute),
				ResolvedAt:      &now,
				DurationMinutes: 1,
				IsIndexable:     false,
			},
		},
	}, 90, now)
	return New(cfg, store, slog.Default())
}

func TestPublicAPIAndGEOEndpoints(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()

	// 1. live-status.json
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/live-status.json", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"openai"`) {
		t.Fatalf("live-status failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. llms.txt & llms-full.txt?lang=ru
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/mcp") {
		t.Fatalf("llms.txt failed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms-full.txt?lang=ru", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/ru/status/openai/") {
		t.Fatalf("llms-full.txt?lang=ru failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Markdown mirror (.md and Accept: text/markdown)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ru/status/openai.md", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("markdown .md failed: %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	req := httptest.NewRequest(http.MethodGet, "/rankings/", nil)
	req.Header.Set("Accept", "text/markdown")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "90-Day SLA") {
		t.Fatalf("Accept markdown failed: %d", rec.Code)
	}

	// 4. RSS & 7-locale Sitemap (thin-content incident must be excluded!)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rss.xml", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Chat Completions elevated 503") {
		t.Fatalf("rss.xml failed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/sitemap-ru.xml") {
		t.Fatalf("sitemap.xml missing ru: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap-ru.xml", nil))
	sm := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(sm, "/ru/status/openai/") || strings.Contains(sm, "/internal/") || strings.Contains(sm, "/incident/openai/2/") {
		t.Fatalf("unexpected sitemap-ru.xml: %s", sm)
	}
}

func TestMCPSecurityAndTools(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()

	// Reject >16 KiB body with 413 + no-store + noindex.
	oversize := bytes.Repeat([]byte("a"), mcpMaxBodyBytes+100)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(oversize)))
	if rec.Code != http.StatusRequestEntityTooLarge || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Fatalf("expected 413 with no-store/noindex, got %d cc=%q robots=%q", rec.Code, rec.Header().Get("Cache-Control"), rec.Header().Get("X-Robots-Tag"))
	}

	// Call get_service_status tool.
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_service_status","arguments":{"service_slug":"openai"}}}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("mcp tools/call failed: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out["error"] != nil {
		t.Fatalf("unexpected mcp response: %s", rec.Body.String())
	}
}
