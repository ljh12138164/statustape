package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"statustape/internal/config"
	"statustape/internal/connectors"
	"statustape/internal/db"
)

type Scheduler struct {
	cfg        *config.Config
	store      db.Store
	connectors map[string]connectors.Connector
	logger     *slog.Logger

	mu             sync.Mutex
	dueAt          map[string]time.Time
	lastPrune      time.Time
	lastIndexNowAt time.Time
	httpClient     *http.Client
}

func New(cfg *config.Config, store db.Store, conns map[string]connectors.Connector, logger *slog.Logger) *Scheduler {
	due := make(map[string]time.Time, len(cfg.Services))
	now := time.Now().UTC()
	for _, svc := range cfg.Services {
		if !svc.Enabled {
			continue
		}
		due[svc.Slug] = now.Add(cfg.BootDelay + time.Duration(svc.StaggerSeconds)*time.Second)
	}
	return &Scheduler{
		cfg:        cfg,
		store:      store,
		connectors: conns,
		logger:     logger,
		dueAt:      due,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	s.logger.Info("serial staggered status scheduler started",
		"max_concurrency", s.cfg.MaxConcurrency,
		"gap_seconds", int(s.cfg.GapBetweenJobs.Seconds()),
		"services", len(s.cfg.Services),
	)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler stopping")
			return
		case now := <-ticker.C:
			if time.Since(s.lastPrune) > 12*time.Hour {
				_ = s.store.PruneOldPollRuns(ctx, 7)
				s.lastPrune = time.Now().UTC()
			}
			svc, ok := s.nextDue(now.UTC())
			if !ok {
				continue
			}
			_ = s.runSingle(ctx, svc)
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.cfg.GapBetweenJobs):
			}
		}
	}
}

type RunReport struct {
	Total   int
	OK      int
	Failed  int
	Results []ServiceRunSummary
}

type ServiceRunSummary struct {
	Slug       string
	Status     string
	Components int
	Incidents  int
	DurationMS int
	Err        string
}

func (s *Scheduler) RunOnce(ctx context.Context, filterSlug string) (*RunReport, error) {
	rep := &RunReport{}
	ran := 0
	for _, svc := range s.cfg.Services {
		if !svc.Enabled {
			continue
		}
		if filterSlug != "" && svc.Slug != filterSlug {
			continue
		}
		if ran > 0 && s.cfg.GapBetweenJobs > 0 {
			// Keep polite inter-source pause during manual collect (capped at 500ms for snappy CLI UX).
			pause := min(s.cfg.GapBetweenJobs, 500*time.Millisecond)
			select {
			case <-ctx.Done():
				return rep, ctx.Err()
			case <-time.After(pause):
			}
		}
		summary := s.runSingle(ctx, svc)
		rep.Total++
		if summary.Err == "" {
			rep.OK++
		} else {
			rep.Failed++
		}
		rep.Results = append(rep.Results, summary)
		ran++
	}
	if filterSlug != "" && ran == 0 {
		return rep, fmt.Errorf("service %q not found or disabled", filterSlug)
	}
	return rep, nil
}

func (s *Scheduler) nextDue(now time.Time) (config.ServiceConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var chosen config.ServiceConfig
	var earliest time.Time
	found := false
	for _, svc := range s.cfg.Services {
		if !svc.Enabled {
			continue
		}
		due, ok := s.dueAt[svc.Slug]
		if !ok || due.After(now) {
			continue
		}
		if !found || due.Before(earliest) {
			chosen = svc
			earliest = due
			found = true
		}
	}
	if !found {
		return config.ServiceConfig{}, false
	}
	s.dueAt[chosen.Slug] = now.Add(time.Duration(chosen.IntervalSeconds) * time.Second)
	return chosen, true
}

func (s *Scheduler) runSingle(ctx context.Context, svc config.ServiceConfig) ServiceRunSummary {
	conn, ok := s.connectors[svc.ConnectorType]
	if !ok {
		return ServiceRunSummary{Slug: svc.Slug, Err: "unknown connector " + svc.ConnectorType}
	}

	started := time.Now().UTC()
	pollCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	res, err := conn.Fetch(pollCtx, svc)
	cancel()
	durMS := int(time.Since(started).Milliseconds())

	if err != nil {
		code := 0
		if res != nil {
			code = res.HTTPStatus
		}
		_ = s.store.RecordPollFailure(ctx, svc.Slug, code, err.Error(), durMS, time.Now().UTC())
		s.logger.Warn("service poll failed", "service", svc.Slug, "http", code, "ms", durMS, "err", err)
		return ServiceRunSummary{Slug: svc.Slug, Status: "error", DurationMS: durMS, Err: err.Error()}
	}

	newIDs, saveErr := s.store.RecordPollSuccess(ctx, svc.Slug, res, durMS, time.Now().UTC())
	if saveErr != nil {
		s.logger.Error("persist poll failed", "service", svc.Slug, "err", saveErr)
		return ServiceRunSummary{Slug: svc.Slug, Status: "db_error", DurationMS: durMS, Err: saveErr.Error()}
	}
	s.logger.Info("service polled",
		"service", svc.Slug,
		"status", res.OverallStatus,
		"components", len(res.Components),
		"incidents", len(res.Incidents),
		"new_indexable", len(newIDs),
		"ms", durMS,
	)

	if len(newIDs) > 0 && s.cfg.IndexNowKey != "" {
		s.notifyIndexNow(ctx, svc.Slug, newIDs)
	}
	return ServiceRunSummary{
		Slug:       svc.Slug,
		Status:     res.OverallStatus,
		Components: len(res.Components),
		Incidents:  len(res.Incidents),
		DurationMS: durMS,
	}
}

func (s *Scheduler) notifyIndexNow(ctx context.Context, slug string, ids []int64) {
	s.mu.Lock()
	if time.Since(s.lastIndexNowAt) < 5*time.Minute {
		s.mu.Unlock()
		return
	}
	s.lastIndexNowAt = time.Now().UTC()
	s.mu.Unlock()

	u, err := url.Parse(s.cfg.PublicSiteURL)
	if err != nil || u.Host == "" {
		return
	}
	origin := strings.TrimRight(s.cfg.PublicSiteURL, "/")
	urlList := make([]string, 0, len(ids)+2)
	urlList = append(urlList, origin+"/status/"+slug+"/", origin+"/ru/status/"+slug+"/")
	for _, id := range ids {
		urlList = append(urlList, fmt.Sprintf("%s/incident/%s/%d/", origin, slug, id))
	}
	payload, _ := json.Marshal(map[string]any{
		"host":        u.Host,
		"key":         s.cfg.IndexNowKey,
		"keyLocation": origin + "/indexnow-key.txt",
		"urlList":     urlList,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.indexnow.org/indexnow", bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}
