package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"statustape/internal/config"
	"statustape/internal/db"
	"statustape/internal/model"
)

var supportedLocales = []string{"en", "zh", "ru", "ja", "ko", "es", "de"}

type Server struct {
	cfg     *config.Config
	store   db.Store
	logger  *slog.Logger
	mux     *http.ServeMux
	mcpGate chan struct{}

	liveMu       sync.Mutex
	liveCache    *model.LiveStatusSnapshot
	liveCacheExp time.Time

	servicesMu       sync.Mutex
	servicesCache    []model.ServiceSummary
	servicesCacheExp time.Time
}

func New(cfg *config.Config, store db.Store, logger *slog.Logger) *Server {
	s := &Server{
		cfg:     cfg,
		store:   store,
		logger:  logger,
		mux:     http.NewServeMux(),
		mcpGate: make(chan struct{}, 2),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", s.cfg.CORSAllowOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, MCP-Protocol-Version, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if strings.HasSuffix(r.URL.Path, ".md") && s.tryServeMarkdown(w, r, true) {
				return
			}
			if wantsMarkdown(r) && s.tryServeMarkdown(w, r, false) {
				return
			}
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/live-status.json", s.handleLiveStatus)
	s.mux.HandleFunc("GET /api/v1/services", s.handleServices)
	s.mux.HandleFunc("GET /api/v1/services/{slug}", s.handleServiceDetail)
	s.mux.HandleFunc("GET /api/v1/incidents", s.handleIncidents)
	s.mux.HandleFunc("GET /api/v1/incidents/{id}", s.handleIncidentDetail)
	s.mux.HandleFunc("GET /api/v1/rankings", s.handleRankings)
	s.mux.HandleFunc("GET /badge/{slug}", s.handleBadgeSVG)
	s.mux.HandleFunc("GET /internal/diagnostics", s.handleDiagnostics)

	// RSS 2.0 & Atom 1.0 feeds
	s.mux.HandleFunc("GET /rss.xml", s.handleRSSFeed)
	s.mux.HandleFunc("GET /feed.xml", s.handleRSSFeed)
	s.mux.HandleFunc("GET /atom.xml", s.handleAtomFeed)
	s.mux.HandleFunc("GET /feed.atom", s.handleAtomFeed)

	// GEO & Discovery
	s.mux.HandleFunc("GET /llms.txt", s.handleLLMsTxt)
	s.mux.HandleFunc("GET /llms-full.txt", s.handleLLMsFullTxt)
	s.mux.HandleFunc("GET /indexnow-key.txt", s.handleIndexNowKey)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemapIndex)
	for _, loc := range supportedLocales {
		localeCode := loc
		s.mux.HandleFunc("GET /sitemap-"+localeCode+".xml", func(w http.ResponseWriter, r *http.Request) {
			s.handleLocaleSitemap(w, r, localeCode)
		})
	}

	// Strictly Read-Only Streamable HTTP MCP
	s.mux.HandleFunc("/mcp", s.handleMCP)
	s.mux.HandleFunc("GET /mcp/server-card", s.handleMCPServerCard)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"service":        "statustape",
		"scheduler_mode": fmt.Sprintf("serial(max=%d,gap=%ds)", s.cfg.MaxConcurrency, int(s.cfg.GapBetweenJobs.Seconds())),
		"time":           time.Now().UTC(),
	})
}

func (s *Server) getLiveStatusCached(ctx context.Context) (*model.LiveStatusSnapshot, error) {
	now := time.Now()
	s.liveMu.Lock()
	if s.liveCache != nil && now.Before(s.liveCacheExp) {
		cached := s.liveCache
		s.liveMu.Unlock()
		return cached, nil
	}
	s.liveMu.Unlock()

	snap, err := s.store.GetLiveStatus(ctx)
	if err != nil {
		return nil, err
	}
	s.liveMu.Lock()
	s.liveCache = snap
	s.liveCacheExp = time.Now().Add(30 * time.Second)
	s.liveMu.Unlock()
	return snap, nil
}

func (s *Server) handleLiveStatus(w http.ResponseWriter, r *http.Request) {
	snap, err := s.getLiveStatusCached(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) getServicesCached(ctx context.Context) ([]model.ServiceSummary, error) {
	now := time.Now()
	s.servicesMu.Lock()
	if s.servicesCache != nil && now.Before(s.servicesCacheExp) {
		cached := s.servicesCache
		s.servicesMu.Unlock()
		return cached, nil
	}
	s.servicesMu.Unlock()

	list, err := s.store.ListServices(ctx, "", "")
	if err != nil {
		return nil, err
	}
	s.servicesMu.Lock()
	s.servicesCache = list
	s.servicesCacheExp = time.Now().Add(30 * time.Second)
	s.servicesMu.Unlock()
	return list, nil
}

func (s *Server) handleServices(w http.ResponseWriter, r *http.Request) {
	cat := strings.TrimSpace(r.URL.Query().Get("category"))
	st := strings.TrimSpace(r.URL.Query().Get("status"))
	all, err := s.getServicesCached(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	list := make([]model.ServiceSummary, 0, len(all))
	for _, svc := range all {
		if cat != "" && svc.Category != cat {
			continue
		}
		if st != "" && svc.OverallStatus != st {
			continue
		}
		list = append(list, svc)
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(list),
		"services": list,
	})
}

func (s *Server) handleServiceDetail(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	days := parseIntDefault(r.URL.Query().Get("days"), 90)
	limit := parseIntDefault(r.URL.Query().Get("limit"), 30)
	detail, err := s.store.GetServiceDetail(r.Context(), slug, days, limit)
	if errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleIncidents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	indexableOnly := strings.EqualFold(q.Get("indexable"), "true") || q.Get("indexable") == "1"
	list, err := s.store.ListIncidents(r.Context(), db.IncidentFilter{
		Service:       strings.TrimSpace(q.Get("service")),
		Category:      strings.TrimSpace(q.Get("category")),
		Impact:        strings.TrimSpace(q.Get("impact")),
		Days:          parseIntDefault(q.Get("days"), 30),
		Limit:         parseIntDefault(q.Get("limit"), 50),
		IndexableOnly: indexableOnly,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"count":     len(list),
		"incidents": list,
	})
}

func (s *Server) handleIncidentDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid incident id"})
		return
	}
	inc, err := s.store.GetIncidentByID(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "incident not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"incident": inc})
}

func (s *Server) handleRankings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := parseIntDefault(q.Get("days"), 90)
	if days != 30 && days != 90 && days != 365 {
		days = 90
	}
	cat := strings.TrimSpace(q.Get("category"))
	rows, err := s.store.GetRankings(r.Context(), days, cat)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"days":     days,
		"category": cat,
		"rankings": rows,
	})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	diag, err := s.store.GetDiagnostics(r.Context(), 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, diag)
}

func (s *Server) handleIndexNowKey(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.IndexNowKey == "" {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(s.cfg.IndexNowKey))
}

func (s *Server) handleSitemapIndex(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	nowStr := time.Now().UTC().Format("2006-01-02")
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, loc := range supportedLocales {
		b.WriteString(fmt.Sprintf("  <sitemap><loc>%s/sitemap-%s.xml</loc><lastmod>%s</lastmod></sitemap>\n", origin, loc, nowStr))
	}
	b.WriteString(`</sitemapindex>`)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handleLocaleSitemap(w http.ResponseWriter, r *http.Request, locale string) {
	origin := s.publicOrigin(r)
	prefix := ""
	if locale != "en" {
		prefix = "/" + locale
	}
	nowStr := time.Now().UTC().Format("2006-01-02")
	staticPaths := []string{
		"/",
		"/rankings/",
		"/compare/",
		"/errors/claude-529-overloaded/",
		"/errors/openai-429-rate-limit/",
		"/errors/cloudflare-520-522-524/",
		"/mcp-guide/",
		"/about/",
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range staticPaths {
		b.WriteString(fmt.Sprintf("  <url><loc>%s%s%s</loc><lastmod>%s</lastmod></url>\n", origin, prefix, p, nowStr))
	}
	for _, svc := range s.cfg.Services {
		if !svc.Enabled {
			continue
		}
		b.WriteString(fmt.Sprintf("  <url><loc>%s%s/status/%s/</loc><lastmod>%s</lastmod></url>\n", origin, prefix, svc.Slug, nowStr))
	}
	// Only indexable incidents (>=5m or >=minor) enter sitemaps.
	incs, _ := s.store.ListIncidents(r.Context(), db.IncidentFilter{IndexableOnly: true, Days: 365, Limit: 200})
	for _, inc := range incs {
		lm := inc.UpdatedAt.UTC().Format("2006-01-02")
		b.WriteString(fmt.Sprintf("  <url><loc>%s%s/incident/%s/%d/</loc><lastmod>%s</lastmod></url>\n", origin, prefix, inc.ServiceSlug, inc.ID, lm))
	}
	b.WriteString(`</urlset>`)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) publicOrigin(r *http.Request) string {
	base := strings.TrimRight(strings.TrimSpace(s.cfg.PublicSiteURL), "/")
	host := strings.TrimSpace(r.Host)
	hostname := host
	if h, _, ok := strings.Cut(host, ":"); ok && !strings.HasPrefix(host, "[") {
		hostname = h
	}
	if (hostname == "localhost" || hostname == "127.0.0.1" || hostname == "[::1]") && host != "" {
		return "http://" + host
	}
	if base != "" {
		return base
	}
	return "https://status.ljhboard.cn"
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseIntDefault(raw string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	return n
}
