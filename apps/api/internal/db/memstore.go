package db

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"statustape/internal/config"
	"statustape/internal/model"
)

var ErrNotFound = errors.New("not found")

type memService struct {
	cfg                 config.ServiceConfig
	overallStatus       string
	statusDescription   string
	activeIncidentCount int
	lastCheckedAt       *time.Time
	lastOKAt            *time.Time
	lastChangedAt       *time.Time
	lastRelayFallbackAt *time.Time
	consecutiveFailures int
	lastError           string
}

type MemStore struct {
	mu           sync.RWMutex
	serviceOrder []string
	services     map[string]*memService
	components   map[string][]model.Component
	incidents    map[int64]*model.Incident
	incByKey     map[string]int64
	nextIncID    int64
	pollRuns     []model.PollRun
	nextRunID    int64
}

func NewMemStore() *MemStore {
	return &MemStore{
		services:   make(map[string]*memService),
		components: make(map[string][]model.Component),
		incidents:  make(map[int64]*model.Incident),
		incByKey:   make(map[string]int64),
		nextIncID:  1,
		nextRunID:  1,
	}
}

func (m *MemStore) Close()                      {}
func (m *MemStore) Ping(_ context.Context) error { return nil }

func (m *MemStore) SyncServices(_ context.Context, services []config.ServiceConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.serviceOrder = m.serviceOrder[:0]
	for _, svc := range services {
		m.serviceOrder = append(m.serviceOrder, svc.Slug)
		if cur, ok := m.services[svc.Slug]; ok {
			cur.cfg = svc
		} else {
			m.services[svc.Slug] = &memService{
				cfg:           svc,
				overallStatus: model.StatusUnknown,
			}
		}
	}
	return nil
}

func (m *MemStore) RecordPollSuccess(_ context.Context, slug string, res *model.PollResult, durationMS int, observedAt time.Time) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	svc, ok := m.services[slug]
	if !ok {
		return nil, ErrNotFound
	}
	ts := observedAt.UTC()
	if svc.overallStatus != res.OverallStatus {
		svc.lastChangedAt = &ts
	}
	svc.overallStatus = res.OverallStatus
	svc.statusDescription = res.StatusDescription
	svc.lastCheckedAt = &ts
	svc.lastOKAt = &ts
	if res.UsedRelayFallback {
		svc.lastRelayFallbackAt = &ts
	}
	svc.consecutiveFailures = 0
	svc.lastError = ""

	comps := make([]model.Component, len(res.Components))
	copy(comps, res.Components)
	m.components[slug] = comps

	var newIndexable []int64
	for _, inc := range res.Incidents {
		if strings.TrimSpace(inc.ExternalID) == "" {
			continue
		}
		key := slug + "\x00" + inc.ExternalID
		if existingID, exists := m.incByKey[key]; exists {
			cur := m.incidents[existingID]
			wasIndexable := cur.IsIndexable
			cur.Title = inc.Title
			cur.Impact = inc.Impact
			cur.Status = inc.Status
			cur.ResolvedAt = inc.ResolvedAt
			cur.DurationMinutes = inc.DurationMinutes
			if len(inc.AffectedComponents) > 0 {
				cur.AffectedComponents = append([]string(nil), inc.AffectedComponents...)
			}
			if inc.OfficialURL != "" {
				cur.OfficialURL = inc.OfficialURL
			}
			if inc.Summary != "" {
				cur.Summary = inc.Summary
			}
			cur.IsIndexable = cur.IsIndexable || inc.IsIndexable
			cur.UpdatedAt = ts
			cur.Updates = mergeUpdates(cur.Updates, inc.Updates)
			if !wasIndexable && cur.IsIndexable {
				newIndexable = append(newIndexable, existingID)
			}
		} else {
			id := m.nextIncID
			m.nextIncID++
			cp := inc
			cp.ID = id
			cp.ServiceSlug = slug
			cp.ServiceName = svc.cfg.Name
			cp.Category = svc.cfg.Category
			cp.FirstSeenAt = ts
			cp.UpdatedAt = ts
			if cp.AffectedComponents == nil {
				cp.AffectedComponents = []string{}
			}
			cp.Updates = mergeUpdates(nil, inc.Updates)
			m.incidents[id] = &cp
			m.incByKey[key] = id
			if cp.IsIndexable {
				newIndexable = append(newIndexable, id)
			}
		}
	}

	activeCount := 0
	for _, inc := range m.incidents {
		if inc.ServiceSlug == slug && model.IsActiveOutage(*inc) {
			activeCount++
		}
	}
	svc.activeIncidentCount = activeCount

	m.appendRunLocked(model.PollRun{
		ServiceSlug:  slug,
		StartedAt:    ts,
		DurationMS:   durationMS,
		HTTPStatus:   res.HTTPStatus,
		Status:       "ok",
		UsedFallback: res.UsedRelayFallback,
	})
	return newIndexable, nil
}

// RecordPollFailure NEVER marks a service operational on error.
// After >= 2 consecutive failures it flips overall_status to unknown.
func (m *MemStore) RecordPollFailure(_ context.Context, slug string, httpStatus int, errMsg string, durationMS int, observedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	svc, ok := m.services[slug]
	if !ok {
		return ErrNotFound
	}
	ts := observedAt.UTC()
	svc.consecutiveFailures++
	svc.lastCheckedAt = &ts
	svc.lastError = errMsg
	if svc.consecutiveFailures >= 2 || svc.overallStatus == "" {
		if svc.overallStatus != model.StatusUnknown {
			svc.lastChangedAt = &ts
		}
		svc.overallStatus = model.StatusUnknown
	}
	m.appendRunLocked(model.PollRun{
		ServiceSlug:  slug,
		StartedAt:    ts,
		DurationMS:   durationMS,
		HTTPStatus:   httpStatus,
		Status:       "error",
		ErrorMessage: errMsg,
	})
	return nil
}

func (m *MemStore) PruneOldPollRuns(_ context.Context, retentionDays int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	kept := m.pollRuns[:0]
	for _, r := range m.pollRuns {
		if !r.StartedAt.Before(cutoff) {
			kept = append(kept, r)
		}
	}
	m.pollRuns = kept
	return nil
}

func (m *MemStore) appendRunLocked(r model.PollRun) {
	r.ID = m.nextRunID
	m.nextRunID++
	m.pollRuns = append(m.pollRuns, r)
	if len(m.pollRuns) > 500 {
		m.pollRuns = m.pollRuns[len(m.pollRuns)-500:]
	}
}

func (m *MemStore) incidentsForServiceLocked(slug string) []model.Incident {
	var out []model.Incident
	for _, inc := range m.incidents {
		if inc.ServiceSlug == slug {
			out = append(out, *inc)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

func (m *MemStore) GetLiveStatus(_ context.Context) (*model.LiveStatusSnapshot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	snap := &model.LiveStatusSnapshot{
		GeneratedAt:     time.Now().UTC(),
		Services:        make([]model.LiveServiceItem, 0, len(m.serviceOrder)),
		ActiveIncidents: make([]model.LiveIncidentBrief, 0),
	}
	for _, slug := range m.serviceOrder {
		svc := m.services[slug]
		if svc == nil || !svc.cfg.Enabled {
			continue
		}
		snap.TotalServices++
		switch svc.overallStatus {
		case model.StatusOperational:
			snap.Operational++
		case model.StatusUnknown, "":
			snap.Unknown++
		default:
			snap.DegradedOrDown++
		}
		snap.Services = append(snap.Services, model.LiveServiceItem{
			Slug:                slug,
			OverallStatus:       svc.overallStatus,
			ActiveIncidentCount: svc.activeIncidentCount,
			LastCheckedAt:       svc.lastCheckedAt,
			ProbeJitter:         model.ComputeProbeJitter(svc.overallStatus, svc.consecutiveFailures, svc.lastRelayFallbackAt, snap.GeneratedAt),
		})
	}
	for _, inc := range m.incidents {
		if model.IsActiveOutage(*inc) {
			snap.ActiveIncidents = append(snap.ActiveIncidents, model.LiveIncidentBrief{
				ID:          inc.ID,
				ServiceSlug: inc.ServiceSlug,
				ServiceName: inc.ServiceName,
				Title:       inc.Title,
				Impact:      inc.Impact,
				Status:      inc.Status,
				StartedAt:   inc.StartedAt,
				IsIndexable: inc.IsIndexable,
			})
		}
	}
	sort.Slice(snap.ActiveIncidents, func(i, j int) bool {
		return snap.ActiveIncidents[i].StartedAt.After(snap.ActiveIncidents[j].StartedAt)
	})
	if len(snap.ActiveIncidents) > 15 {
		snap.ActiveIncidents = snap.ActiveIncidents[:15]
	}
	return snap, nil
}

func (m *MemStore) ListServices(_ context.Context, category, status string) ([]model.ServiceSummary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := time.Now().UTC()
	out := make([]model.ServiceSummary, 0, len(m.serviceOrder))
	for _, slug := range m.serviceOrder {
		svc := m.services[slug]
		if svc == nil || !svc.cfg.Enabled {
			continue
		}
		if category != "" && svc.cfg.Category != category {
			continue
		}
		if status != "" && svc.overallStatus != status {
			continue
		}
		incs := m.incidentsForServiceLocked(slug)
		totalComps := len(m.components[slug])
		u30, c30, u90, c90, mttr90, days30 := computeSummaryWindows(incs, totalComps, now)
		out = append(out, model.ServiceSummary{
			Slug:                slug,
			Name:                svc.cfg.Name,
			Category:            svc.cfg.Category,
			OfficialURL:         svc.cfg.OfficialURL,
			OverallStatus:       svc.overallStatus,
			StatusDescription:   svc.statusDescription,
			ActiveIncidentCount: svc.activeIncidentCount,
			LastCheckedAt:       svc.lastCheckedAt,
			LastOKAt:            svc.lastOKAt,
			LastChangedAt:       svc.lastChangedAt,
			LastRelayFallbackAt: svc.lastRelayFallbackAt,
			ConsecutiveFailures: svc.consecutiveFailures,
			ProbeJitter:         model.ComputeProbeJitter(svc.overallStatus, svc.consecutiveFailures, svc.lastRelayFallbackAt, now),
			Uptime30d:           u30,
			Uptime90d:           u90,
			Incidents30d:        c30,
			Incidents90d:        c90,
			MTTRMinutes90d:      mttr90,
			RecentDays30:        days30,
		})
	}
	return out, nil
}

func (m *MemStore) GetServiceDetail(_ context.Context, slug string, days, incidentLimit int) (*model.ServiceDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	svc, ok := m.services[slug]
	if !ok || !svc.cfg.Enabled {
		return nil, ErrNotFound
	}
	if days <= 0 {
		days = 90
	}
	if incidentLimit <= 0 {
		incidentLimit = 30
	}
	now := time.Now().UTC()
	allIncs := m.incidentsForServiceLocked(slug)
	totalComps := len(m.components[slug])
	u30, c30, _, _ := computeWindowStats(allIncs, totalComps, 30, now)
	u90, c90, _, mttr90 := computeWindowStats(allIncs, totalComps, 90, now)
	daily := computeDailyRollupsFromIncidents(allIncs, totalComps, days, now)

	incs := make([]model.Incident, 0, len(allIncs))
	for _, inc := range allIncs {
		if inc.Impact == model.ImpactMaintenance {
			continue
		}
		incs = append(incs, inc)
	}

	comps := append([]model.Component(nil), m.components[slug]...)
	sort.SliceStable(comps, func(i, j int) bool {
		si, sj := model.StatusSeverity(comps[i].Status), model.StatusSeverity(comps[j].Status)
		if si != sj {
			return si > sj
		}
		return comps[i].Position < comps[j].Position
	})

	if len(incs) > incidentLimit {
		incs = incs[:incidentLimit]
	}
	if comps == nil {
		comps = make([]model.Component, 0)
	}
	if daily == nil {
		daily = make([]model.DailyRollup, 0)
	}
	if incs == nil {
		incs = make([]model.Incident, 0)
	}

	return &model.ServiceDetail{
		Service: model.ServiceSummary{
			Slug:                slug,
			Name:                svc.cfg.Name,
			Category:            svc.cfg.Category,
			OfficialURL:         svc.cfg.OfficialURL,
			OverallStatus:       svc.overallStatus,
			StatusDescription:   svc.statusDescription,
			ActiveIncidentCount: svc.activeIncidentCount,
			LastCheckedAt:       svc.lastCheckedAt,
			LastOKAt:            svc.lastOKAt,
			LastChangedAt:       svc.lastChangedAt,
			LastRelayFallbackAt: svc.lastRelayFallbackAt,
			ConsecutiveFailures: svc.consecutiveFailures,
			ProbeJitter:         model.ComputeProbeJitter(svc.overallStatus, svc.consecutiveFailures, svc.lastRelayFallbackAt, now),
			Uptime30d:           u30,
			Uptime90d:           u90,
			Incidents30d:        c30,
			Incidents90d:        c90,
			MTTRMinutes90d:      mttr90,
		},
		Components: comps,
		Daily90d:   daily,
		Incidents:  incs,
	}, nil
}

func (m *MemStore) ListIncidents(_ context.Context, f IncidentFilter) ([]model.Incident, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	var cutoff time.Time
	if f.Days > 0 {
		cutoff = time.Now().UTC().AddDate(0, 0, -f.Days)
	}

	var out []model.Incident
	for _, inc := range m.incidents {
		if f.Service != "" && inc.ServiceSlug != f.Service {
			continue
		}
		if f.Category != "" && inc.Category != f.Category {
			continue
		}
		if f.Impact != "" {
			if inc.Impact != f.Impact {
				continue
			}
		} else if inc.Impact == model.ImpactMaintenance {
			continue
		}
		if f.IndexableOnly && !inc.IsIndexable {
			continue
		}
		if !cutoff.IsZero() && inc.StartedAt.Before(cutoff) {
			continue
		}
		cp := *inc
		cp.Updates = nil
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (m *MemStore) GetIncidentByID(_ context.Context, id int64) (*model.Incident, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	inc, ok := m.incidents[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *inc
	cp.Updates = append([]model.IncidentUpdate(nil), inc.Updates...)
	return &cp, nil
}

func (m *MemStore) GetRankings(_ context.Context, days int, category string) ([]model.RankingRow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if days != 30 && days != 90 && days != 365 {
		days = 90
	}
	now := time.Now().UTC()
	var rows []model.RankingRow
	for _, slug := range m.serviceOrder {
		svc := m.services[slug]
		if svc == nil || !svc.cfg.Enabled {
			continue
		}
		if category != "" && svc.cfg.Category != category {
			continue
		}
		incs := m.incidentsForServiceLocked(slug)
		up, cnt, down, mttr := computeWindowStats(incs, len(m.components[slug]), days, now)
		rows = append(rows, model.RankingRow{
			ServiceSlug:     slug,
			ServiceName:     svc.cfg.Name,
			Category:        svc.cfg.Category,
			OverallStatus:   svc.overallStatus,
			UptimePct:       up,
			IncidentCount:   cnt,
			DowntimeMinutes: down,
			MTTRMinutes:     mttr,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].UptimePct != rows[j].UptimePct {
			return rows[i].UptimePct > rows[j].UptimePct
		}
		if rows[i].IncidentCount != rows[j].IncidentCount {
			return rows[i].IncidentCount < rows[j].IncidentCount
		}
		return rows[i].ServiceName < rows[j].ServiceName
	})
	return rows, nil
}

func (m *MemStore) GetDiagnostics(_ context.Context, limit int) (*Diagnostics, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	runs := make([]model.PollRun, 0, min(limit, len(m.pollRuns)))
	for i := len(m.pollRuns) - 1; i >= 0 && len(runs) < limit; i-- {
		runs = append(runs, m.pollRuns[i])
	}
	return &Diagnostics{
		GeneratedAt: time.Now().UTC(),
		Services:    len(m.services),
		RecentRuns:  runs,
	}, nil
}

func mergeUpdates(existing, incoming []model.IncidentUpdate) []model.IncidentUpdate {
	byExt := make(map[string]model.IncidentUpdate, len(existing)+len(incoming))
	for _, u := range existing {
		byExt[u.ExternalUpdateID] = u
	}
	for _, u := range incoming {
		byExt[u.ExternalUpdateID] = u
	}
	out := make([]model.IncidentUpdate, 0, len(byExt))
	for _, u := range byExt {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}
