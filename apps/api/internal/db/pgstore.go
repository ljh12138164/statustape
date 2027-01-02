package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"statustape/internal/config"
	"statustape/internal/model"
	"statustape/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct {
	pool *pgxpool.Pool
}

func NewPGStore(ctx context.Context, databaseURL string, maxConns int32) (*PGStore, error) {
	pcfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if maxConns <= 0 {
		maxConns = 3
	}
	pcfg.MaxConns = maxConns
	pcfg.MinConns = 1
	pcfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if _, err := pool.Exec(ctx, migrations.InitSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return &PGStore{pool: pool}, nil
}

func (s *PGStore) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *PGStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PGStore) SyncServices(ctx context.Context, services []config.ServiceConfig) error {
	for _, svc := range services {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO services (slug, name, category, connector_type, endpoint_url, incidents_url, official_url, relay_mode, interval_seconds, enabled)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (slug) DO UPDATE SET
				name = EXCLUDED.name,
				category = EXCLUDED.category,
				connector_type = EXCLUDED.connector_type,
				endpoint_url = EXCLUDED.endpoint_url,
				incidents_url = EXCLUDED.incidents_url,
				official_url = EXCLUDED.official_url,
				relay_mode = EXCLUDED.relay_mode,
				interval_seconds = EXCLUDED.interval_seconds,
				enabled = EXCLUDED.enabled`,
			svc.Slug, svc.Name, svc.Category, svc.ConnectorType, svc.EndpointURL,
			svc.IncidentsURL, svc.OfficialURL, svc.RelayMode, svc.IntervalSeconds, svc.Enabled,
		)
		if err != nil {
			return fmt.Errorf("sync service %s: %w", svc.Slug, err)
		}
	}
	return nil
}

func (s *PGStore) RecordPollSuccess(ctx context.Context, slug string, res *model.PollResult, durationMS int, observedAt time.Time) ([]int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	ts := observedAt.UTC()
	var newIndexable []int64

	// Replace current component snapshot for this service.
	if _, err := tx.Exec(ctx, `DELETE FROM service_components WHERE service_slug = $1`, slug); err != nil {
		return nil, err
	}
	for _, comp := range res.Components {
		if _, err := tx.Exec(ctx, `
			INSERT INTO service_components (service_slug, component_key, name, group_name, status, position, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (service_slug, component_key) DO UPDATE SET
				name = EXCLUDED.name,
				group_name = EXCLUDED.group_name,
				status = EXCLUDED.status,
				position = EXCLUDED.position,
				updated_at = EXCLUDED.updated_at`,
			slug, comp.ComponentKey, comp.Name, comp.GroupName, comp.Status, comp.Position, comp.UpdatedAt,
		); err != nil {
			return nil, err
		}
	}

	// Idempotent incident + timeline archive.
	for _, inc := range res.Incidents {
		if strings.TrimSpace(inc.ExternalID) == "" {
			continue
		}
		affectedJSON, _ := json.Marshal(inc.AffectedComponents)
		if len(affectedJSON) == 0 || string(affectedJSON) == "null" {
			affectedJSON = []byte("[]")
		}

		var prevIndexable bool
		var existingID int64
		err := tx.QueryRow(ctx, `
			SELECT id, is_indexable FROM incidents WHERE service_slug = $1 AND external_id = $2`,
			slug, inc.ExternalID,
		).Scan(&existingID, &prevIndexable)

		var incID int64
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				INSERT INTO incidents (service_slug, external_id, title, impact, status, started_at, resolved_at, duration_minutes, affected_components, official_url, summary, is_indexable, first_seen_at, updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12,$13,$13)
				RETURNING id`,
				slug, inc.ExternalID, inc.Title, inc.Impact, inc.Status, inc.StartedAt,
				inc.ResolvedAt, inc.DurationMinutes, string(affectedJSON), inc.OfficialURL,
				inc.Summary, inc.IsIndexable, ts,
			).Scan(&incID)
			if err != nil {
				return nil, err
			}
			if inc.IsIndexable {
				newIndexable = append(newIndexable, incID)
			}
		} else if err == nil {
			incID = existingID
			nextIndexable := prevIndexable || inc.IsIndexable
			if _, err := tx.Exec(ctx, `
				UPDATE incidents SET
					title = $2,
					impact = $3,
					status = $4,
					resolved_at = COALESCE($5, resolved_at),
					duration_minutes = GREATEST(duration_minutes, $6),
					affected_components = CASE WHEN jsonb_array_length($7::jsonb) > 0 THEN $7::jsonb ELSE affected_components END,
					official_url = CASE WHEN $8 <> '' THEN $8 ELSE official_url END,
					summary = CASE WHEN $9 <> '' THEN $9 ELSE summary END,
					is_indexable = $10,
					updated_at = $11
				WHERE id = $1`,
				incID, inc.Title, inc.Impact, inc.Status, inc.ResolvedAt, inc.DurationMinutes,
				string(affectedJSON), inc.OfficialURL, inc.Summary, nextIndexable, ts,
			); err != nil {
				return nil, err
			}
			if !prevIndexable && nextIndexable {
				newIndexable = append(newIndexable, incID)
			}
		} else {
			return nil, err
		}

		for _, u := range inc.Updates {
			if strings.TrimSpace(u.ExternalUpdateID) == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO incident_updates (incident_id, external_update_id, status, body, created_at)
				VALUES ($1,$2,$3,$4,$5)
				ON CONFLICT (incident_id, external_update_id) DO UPDATE SET
					status = EXCLUDED.status,
					body = EXCLUDED.body`,
				incID, u.ExternalUpdateID, u.Status, u.Body, u.CreatedAt,
			); err != nil {
				return nil, err
			}
		}
	}

	var activeCount int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM incidents
		WHERE service_slug = $1
		  AND impact <> 'maintenance'
		  AND status NOT IN ('resolved', 'postmortem', 'scheduled', 'completed')`,
		slug,
	).Scan(&activeCount); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE services SET
			last_changed_at = CASE WHEN overall_status <> $2 THEN $4 ELSE last_changed_at END,
			overall_status = $2,
			status_description = $3,
			active_incident_count = $5,
			last_checked_at = $4,
			last_ok_at = $4,
			last_relay_fallback_at = CASE WHEN $6 THEN $4 ELSE last_relay_fallback_at END,
			consecutive_failures = 0,
			last_error = ''
		WHERE slug = $1`,
		slug, res.OverallStatus, res.StatusDescription, ts, activeCount, res.UsedRelayFallback,
	); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO poll_runs (service_slug, started_at, duration_ms, http_status, status, used_fallback)
		VALUES ($1,$2,$3,$4,'ok',$5)`,
		slug, ts, durationMS, res.HTTPStatus, res.UsedRelayFallback,
	); err != nil {
		return nil, err
	}

	// Recompute 90-day daily_rollups for this service from persisted incidents.
	incs, err := queryServiceIncidentsTx(ctx, tx, slug, 90)
	if err != nil {
		return nil, err
	}
	rollups := computeDailyRollupsFromIncidents(incs, len(res.Components), 90, ts)
	for _, r := range rollups {
		if _, err := tx.Exec(ctx, `
			INSERT INTO daily_rollups (service_slug, day_utc, downtime_minutes, degraded_minutes, incident_count, worst_impact, uptime_pct)
			VALUES ($1,$2::date,$3,$4,$5,$6,$7)
			ON CONFLICT (service_slug, day_utc) DO UPDATE SET
				downtime_minutes = EXCLUDED.downtime_minutes,
				degraded_minutes = EXCLUDED.degraded_minutes,
				incident_count = EXCLUDED.incident_count,
				worst_impact = EXCLUDED.worst_impact,
				uptime_pct = EXCLUDED.uptime_pct`,
			slug, r.DayUTC, r.DowntimeMinutes, r.DegradedMinutes, r.IncidentCount, r.WorstImpact, r.UptimePct,
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return newIndexable, nil
}

func (s *PGStore) RecordPollFailure(ctx context.Context, slug string, httpStatus int, errMsg string, durationMS int, observedAt time.Time) error {
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ts := observedAt.UTC()
	if _, err := tx.Exec(ctx, `
		UPDATE services SET
			consecutive_failures = consecutive_failures + 1,
			last_checked_at = $2,
			last_error = $3,
			overall_status = CASE WHEN consecutive_failures + 1 >= 2 THEN 'unknown' ELSE overall_status END,
			last_changed_at = CASE WHEN consecutive_failures + 1 >= 2 AND overall_status <> 'unknown' THEN $2 ELSE last_changed_at END
		WHERE slug = $1`,
		slug, ts, errMsg,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO poll_runs (service_slug, started_at, duration_ms, http_status, status, error_message)
		VALUES ($1,$2,$3,$4,'error',$5)`,
		slug, ts, durationMS, httpStatus, errMsg,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) PruneOldPollRuns(ctx context.Context, retentionDays int) error {
	if retentionDays <= 0 {
		retentionDays = 7
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM poll_runs WHERE started_at < NOW() - make_interval(days => $1::int)`, retentionDays)
	return err
}

func queryServiceIncidentsTx(ctx context.Context, tx pgx.Tx, slug string, days int) ([]model.Incident, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, service_slug, external_id, title, impact, status, started_at, resolved_at, duration_minutes, affected_components, is_indexable
		FROM incidents
		WHERE service_slug = $1
		  AND impact <> 'maintenance'
		  AND started_at >= NOW() - make_interval(days => $2::int)
		ORDER BY started_at DESC`,
		slug, days+1,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Incident, 0)
	for rows.Next() {
		var inc model.Incident
		var compRaw []byte
		if err := rows.Scan(&inc.ID, &inc.ServiceSlug, &inc.ExternalID, &inc.Title, &inc.Impact, &inc.Status, &inc.StartedAt, &inc.ResolvedAt, &inc.DurationMinutes, &compRaw, &inc.IsIndexable); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(compRaw, &inc.AffectedComponents)
		if inc.AffectedComponents == nil {
			inc.AffectedComponents = []string{}
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *PGStore) GetLiveStatus(ctx context.Context) (*model.LiveStatusSnapshot, error) {
	snap := &model.LiveStatusSnapshot{
		GeneratedAt:     time.Now().UTC(),
		Services:        make([]model.LiveServiceItem, 0, 32),
		ActiveIncidents: make([]model.LiveIncidentBrief, 0),
	}
	rows, err := s.pool.Query(ctx, `
		SELECT slug, overall_status, active_incident_count, last_checked_at, consecutive_failures, last_relay_fallback_at
		FROM services WHERE enabled = TRUE ORDER BY category, slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := snap.GeneratedAt
	for rows.Next() {
		var it model.LiveServiceItem
		var fails int
		var lastFB *time.Time
		if err := rows.Scan(&it.Slug, &it.OverallStatus, &it.ActiveIncidentCount, &it.LastCheckedAt, &fails, &lastFB); err != nil {
			return nil, err
		}
		it.ProbeJitter = model.ComputeProbeJitter(it.OverallStatus, fails, lastFB, now)
		snap.TotalServices++
		switch it.OverallStatus {
		case model.StatusOperational:
			snap.Operational++
		case model.StatusUnknown, "":
			snap.Unknown++
		default:
			snap.DegradedOrDown++
		}
		snap.Services = append(snap.Services, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	incRows, err := s.pool.Query(ctx, `
		SELECT i.id, i.service_slug, s.name, i.title, i.impact, i.status, i.started_at, i.is_indexable
		FROM incidents i JOIN services s ON s.slug = i.service_slug
		WHERE s.enabled = TRUE
		  AND i.impact <> 'maintenance'
		  AND i.status NOT IN ('resolved', 'postmortem', 'scheduled', 'completed')
		ORDER BY i.started_at DESC LIMIT 15`)
	if err != nil {
		return nil, err
	}
	defer incRows.Close()
	for incRows.Next() {
		var b model.LiveIncidentBrief
		if err := incRows.Scan(&b.ID, &b.ServiceSlug, &b.ServiceName, &b.Title, &b.Impact, &b.Status, &b.StartedAt, &b.IsIndexable); err != nil {
			return nil, err
		}
		snap.ActiveIncidents = append(snap.ActiveIncidents, b)
	}
	return snap, incRows.Err()
}

func (s *PGStore) ListServices(ctx context.Context, category, status string) ([]model.ServiceSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT slug, name, category, official_url, overall_status, status_description, active_incident_count,
		       last_checked_at, last_ok_at, last_changed_at, last_relay_fallback_at, consecutive_failures
		FROM services
		WHERE enabled = TRUE
		  AND ($1 = '' OR category = $1)
		  AND ($2 = '' OR overall_status = $2)
		ORDER BY category, slug`,
		category, status,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	var list []model.ServiceSummary
	for rows.Next() {
		var svc model.ServiceSummary
		if err := rows.Scan(
			&svc.Slug, &svc.Name, &svc.Category, &svc.OfficialURL, &svc.OverallStatus,
			&svc.StatusDescription, &svc.ActiveIncidentCount, &svc.LastCheckedAt,
			&svc.LastOKAt, &svc.LastChangedAt, &svc.LastRelayFallbackAt, &svc.ConsecutiveFailures,
		); err != nil {
			return nil, err
		}
		svc.ProbeJitter = model.ComputeProbeJitter(svc.OverallStatus, svc.ConsecutiveFailures, svc.LastRelayFallbackAt, now)
		list = append(list, svc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	compCounts := s.componentCountsByService(ctx)
	incsByService, _ := s.listAllRecentIncidents(ctx, 96)
	for i := range list {
		incs := incsByService[list[i].Slug]
		tc := compCounts[list[i].Slug]
		u30, c30, u90, c90, mttr90, recent30 := computeSummaryWindows(incs, tc, now)
		list[i].Uptime30d = u30
		list[i].Uptime90d = u90
		list[i].Incidents30d = c30
		list[i].Incidents90d = c90
		list[i].MTTRMinutes90d = mttr90
		list[i].RecentDays30 = recent30
	}
	return list, nil
}

func (s *PGStore) listAllRecentIncidents(ctx context.Context, days int) (map[string][]model.Incident, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.service_slug, s.name, s.category, i.external_id, i.title, i.impact, i.status,
		       i.started_at, i.resolved_at, i.duration_minutes, i.affected_components, i.official_url,
		       i.summary, i.is_indexable, i.first_seen_at, i.updated_at
		FROM incidents i JOIN services s ON s.slug = i.service_slug
		WHERE s.enabled = TRUE
		  AND i.impact <> 'maintenance'
		  AND i.started_at >= NOW() - make_interval(days => $1::int)
		ORDER BY i.service_slug, i.started_at DESC`,
		days,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, err := scanIncidents(rows)
	if err != nil {
		return nil, err
	}
	grouped := make(map[string][]model.Incident)
	for _, inc := range all {
		grouped[inc.ServiceSlug] = append(grouped[inc.ServiceSlug], inc)
	}
	return grouped, nil
}

func (s *PGStore) componentCountsByService(ctx context.Context) map[string]int {
	out := make(map[string]int)
	rows, err := s.pool.Query(ctx, `SELECT service_slug, count(*) FROM service_components GROUP BY service_slug`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var cnt int
		if rows.Scan(&slug, &cnt) == nil {
			out[slug] = cnt
		}
	}
	return out
}

func (s *PGStore) listServiceIncidents(ctx context.Context, slug string, days, limit int) ([]model.Incident, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.service_slug, s.name, s.category, i.external_id, i.title, i.impact, i.status,
		       i.started_at, i.resolved_at, i.duration_minutes, i.affected_components, i.official_url,
		       i.summary, i.is_indexable, i.first_seen_at, i.updated_at
		FROM incidents i JOIN services s ON s.slug = i.service_slug
		WHERE i.service_slug = $1
		  AND i.impact <> 'maintenance'
		  AND ($2 <= 0 OR i.started_at >= NOW() - make_interval(days => $2::int))
		ORDER BY i.started_at DESC LIMIT $3`,
		slug, days, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIncidents(rows)
}

func (s *PGStore) GetServiceDetail(ctx context.Context, slug string, days, incidentLimit int) (*model.ServiceDetail, error) {
	if days <= 0 {
		days = 90
	}
	if incidentLimit <= 0 {
		incidentLimit = 30
	}
	var svc model.ServiceSummary
	err := s.pool.QueryRow(ctx, `
		SELECT slug, name, category, official_url, overall_status, status_description, active_incident_count,
		       last_checked_at, last_ok_at, last_changed_at, last_relay_fallback_at, consecutive_failures
		FROM services WHERE slug = $1 AND enabled = TRUE`,
		slug,
	).Scan(
		&svc.Slug, &svc.Name, &svc.Category, &svc.OfficialURL, &svc.OverallStatus,
		&svc.StatusDescription, &svc.ActiveIncidentCount, &svc.LastCheckedAt,
		&svc.LastOKAt, &svc.LastChangedAt, &svc.LastRelayFallbackAt, &svc.ConsecutiveFailures,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	compRows, err := s.pool.Query(ctx, `
		SELECT service_slug, component_key, name, group_name, status, position, updated_at
		FROM service_components WHERE service_slug = $1 ORDER BY position ASC`, slug)
	if err != nil {
		return nil, err
	}
	defer compRows.Close()
	comps := make([]model.Component, 0)
	for compRows.Next() {
		var c model.Component
		if err := compRows.Scan(&c.ServiceSlug, &c.ComponentKey, &c.Name, &c.GroupName, &c.Status, &c.Position, &c.UpdatedAt); err != nil {
			return nil, err
		}
		comps = append(comps, c)
	}
	sort.SliceStable(comps, func(i, j int) bool {
		si, sj := model.StatusSeverity(comps[i].Status), model.StatusSeverity(comps[j].Status)
		if si != sj {
			return si > sj
		}
		return comps[i].Position < comps[j].Position
	})

	now := time.Now().UTC()
	svc.ProbeJitter = model.ComputeProbeJitter(svc.OverallStatus, svc.ConsecutiveFailures, svc.LastRelayFallbackAt, now)
	incs, err := s.listServiceIncidents(ctx, slug, 365, 200)
	if err != nil {
		return nil, err
	}
	u30, c30, _, _ := computeWindowStats(incs, len(comps), 30, now)
	u90, c90, _, mttr90 := computeWindowStats(incs, len(comps), 90, now)
	svc.Uptime30d = u30
	svc.Uptime90d = u90
	svc.Incidents30d = c30
	svc.Incidents90d = c90
	svc.MTTRMinutes90d = mttr90
	daily := computeDailyRollupsFromIncidents(incs, len(comps), days, now)
	if len(incs) > incidentLimit {
		incs = incs[:incidentLimit]
	}
	if daily == nil {
		daily = make([]model.DailyRollup, 0)
	}
	if incs == nil {
		incs = make([]model.Incident, 0)
	}
	return &model.ServiceDetail{
		Service:    svc,
		Components: comps,
		Daily90d:   daily,
		Incidents:  incs,
	}, nil
}

func (s *PGStore) ListIncidents(ctx context.Context, f IncidentFilter) ([]model.Incident, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.service_slug, s.name, s.category, i.external_id, i.title, i.impact, i.status,
		       i.started_at, i.resolved_at, i.duration_minutes, i.affected_components, i.official_url,
		       i.summary, i.is_indexable, i.first_seen_at, i.updated_at
		FROM incidents i JOIN services s ON s.slug = i.service_slug
		WHERE s.enabled = TRUE
		  AND ($1 = '' OR i.service_slug = $1)
		  AND ($2 = '' OR s.category = $2)
		  AND (($3 = '' AND i.impact <> 'maintenance') OR ($3 <> '' AND i.impact = $3))
		  AND ($4 = FALSE OR i.is_indexable = TRUE)
		  AND ($5 <= 0 OR i.started_at >= NOW() - make_interval(days => $5::int))
		ORDER BY i.started_at DESC LIMIT $6`,
		f.Service, f.Category, f.Impact, f.IndexableOnly, f.Days, f.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIncidents(rows)
}

func (s *PGStore) GetIncidentByID(ctx context.Context, id int64) (*model.Incident, error) {
	var inc model.Incident
	var compRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT i.id, i.service_slug, s.name, s.category, i.external_id, i.title, i.impact, i.status,
		       i.started_at, i.resolved_at, i.duration_minutes, i.affected_components, i.official_url,
		       i.summary, i.is_indexable, i.first_seen_at, i.updated_at
		FROM incidents i JOIN services s ON s.slug = i.service_slug
		WHERE i.id = $1`, id,
	).Scan(
		&inc.ID, &inc.ServiceSlug, &inc.ServiceName, &inc.Category, &inc.ExternalID, &inc.Title,
		&inc.Impact, &inc.Status, &inc.StartedAt, &inc.ResolvedAt, &inc.DurationMinutes,
		&compRaw, &inc.OfficialURL, &inc.Summary, &inc.IsIndexable, &inc.FirstSeenAt, &inc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(compRaw, &inc.AffectedComponents)
	if inc.AffectedComponents == nil {
		inc.AffectedComponents = []string{}
	}

	uRows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, external_update_id, status, body, created_at
		FROM incident_updates WHERE incident_id = $1 ORDER BY created_at DESC`, id)
	if err != nil {
		return nil, err
	}
	defer uRows.Close()
	for uRows.Next() {
		var u model.IncidentUpdate
		if err := uRows.Scan(&u.ID, &u.IncidentID, &u.ExternalUpdateID, &u.Status, &u.Body, &u.CreatedAt); err != nil {
			return nil, err
		}
		inc.Updates = append(inc.Updates, u)
	}
	return &inc, uRows.Err()
}

func (s *PGStore) GetRankings(ctx context.Context, days int, category string) ([]model.RankingRow, error) {
	if days != 30 && days != 90 && days != 365 {
		days = 90
	}
	svcRows, err := s.pool.Query(ctx, `
		SELECT slug, name, category, overall_status
		FROM services
		WHERE enabled = TRUE AND ($1 = '' OR category = $1)
		ORDER BY category, slug`,
		category,
	)
	if err != nil {
		return nil, err
	}
	defer svcRows.Close()

	type briefSvc struct {
		slug, name, category, status string
	}
	var svcs []briefSvc
	for svcRows.Next() {
		var b briefSvc
		if err := svcRows.Scan(&b.slug, &b.name, &b.category, &b.status); err != nil {
			return nil, err
		}
		svcs = append(svcs, b)
	}
	if err := svcRows.Err(); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	compCounts := s.componentCountsByService(ctx)
	incsByService, _ := s.listAllRecentIncidents(ctx, days+2)
	rows := make([]model.RankingRow, 0, len(svcs))
	for _, svc := range svcs {
		up, cnt, down, mttr := computeWindowStats(incsByService[svc.slug], compCounts[svc.slug], days, now)
		rows = append(rows, model.RankingRow{
			ServiceSlug:     svc.slug,
			ServiceName:     svc.name,
			Category:        svc.category,
			OverallStatus:   svc.status,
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

func (s *PGStore) GetDiagnostics(ctx context.Context, limit int) (*Diagnostics, error) {
	if limit <= 0 {
		limit = 50
	}
	var count int
	_ = s.pool.QueryRow(ctx, `SELECT count(*) FROM services WHERE enabled = TRUE`).Scan(&count)
	rows, err := s.pool.Query(ctx, `
		SELECT id, service_slug, started_at, duration_ms, http_status, status, error_message
		FROM poll_runs ORDER BY started_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []model.PollRun
	for rows.Next() {
		var r model.PollRun
		if err := rows.Scan(&r.ID, &r.ServiceSlug, &r.StartedAt, &r.DurationMS, &r.HTTPStatus, &r.Status, &r.ErrorMessage); err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return &Diagnostics{
		GeneratedAt: time.Now().UTC(),
		Services:    count,
		RecentRuns:  runs,
	}, rows.Err()
}

func scanIncidents(rows pgx.Rows) ([]model.Incident, error) {
	out := make([]model.Incident, 0)
	for rows.Next() {
		var inc model.Incident
		var compRaw []byte
		if err := rows.Scan(
			&inc.ID, &inc.ServiceSlug, &inc.ServiceName, &inc.Category, &inc.ExternalID, &inc.Title,
			&inc.Impact, &inc.Status, &inc.StartedAt, &inc.ResolvedAt, &inc.DurationMinutes,
			&compRaw, &inc.OfficialURL, &inc.Summary, &inc.IsIndexable, &inc.FirstSeenAt, &inc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(compRaw, &inc.AffectedComponents)
		if inc.AffectedComponents == nil {
			inc.AffectedComponents = []string{}
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}
