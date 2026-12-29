package db

import (
	"context"
	"testing"
	"time"

	"statustape/internal/config"
	"statustape/internal/model"
)

func TestFailureNeverReportsOperationalAndFlipsUnknownAtTwo(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	_ = store.SyncServices(ctx, []config.ServiceConfig{
		{Slug: "openai", Name: "OpenAI", Category: "ai", Enabled: true},
	})
	now := time.Now().UTC()

	// Seed healthy state first.
	_, err := store.RecordPollSuccess(ctx, "openai", &model.PollResult{
		OverallStatus: model.StatusOperational,
		HTTPStatus:    200,
	}, 120, now)
	if err != nil {
		t.Fatalf("RecordPollSuccess: %v", err)
	}

	// 1st failure: keeps previous status (not operational override) and increments streak.
	_ = store.RecordPollFailure(ctx, "openai", 502, "upstream 502", 500, now.Add(time.Minute))
	snap1, _ := store.GetLiveStatus(ctx)
	if snap1.Services[0].OverallStatus != model.StatusOperational {
		t.Fatalf("expected 1st transient error to retain prior status, got %q", snap1.Services[0].OverallStatus)
	}

	// 2nd consecutive failure: must flip to unknown.
	_ = store.RecordPollFailure(ctx, "openai", 502, "upstream 502", 500, now.Add(2*time.Minute))
	snap2, _ := store.GetLiveStatus(ctx)
	if snap2.Services[0].OverallStatus != model.StatusUnknown {
		t.Fatalf("expected 2nd consecutive failure to mark unknown, got %q", snap2.Services[0].OverallStatus)
	}
}

func TestIncidentDedupIndexableAndMTTR(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	_ = store.SyncServices(ctx, []config.ServiceConfig{
		{Slug: "openai", Name: "OpenAI", Category: "ai", Enabled: true},
	})
	now := time.Now().UTC()
	t1 := now.Add(-2 * time.Hour)
	r1 := t1.Add(30 * time.Minute)
	t2 := now.Add(-1 * time.Hour)
	r2 := t2.Add(2 * time.Minute)

	res := &model.PollResult{
		OverallStatus: model.StatusOperational,
		HTTPStatus:    200,
		Incidents: []model.Incident{
			{
				ServiceSlug:     "openai",
				ExternalID:      "inc-major",
				Title:           "API 503 Outage",
				Impact:          model.ImpactMajor,
				Status:          "resolved",
				StartedAt:       t1,
				ResolvedAt:      &r1,
				DurationMinutes: 30,
				IsIndexable:     model.ComputeIndexable(model.ImpactMajor, 30),
			},
			{
				ServiceSlug:     "openai",
				ExternalID:      "inc-blip",
				Title:           "2-minute none blip",
				Impact:          model.ImpactNone,
				Status:          "resolved",
				StartedAt:       t2,
				ResolvedAt:      &r2,
				DurationMinutes: 2,
				IsIndexable:     model.ComputeIndexable(model.ImpactNone, 2),
			},
		},
	}

	newIDs1, err := store.RecordPollSuccess(ctx, "openai", res, 100, now)
	if err != nil {
		t.Fatalf("first poll failed: %v", err)
	}
	if len(newIDs1) != 1 {
		t.Fatalf("expected exactly 1 indexable incident (major 30m, not 2m none), got %v", newIDs1)
	}

	// Re-polling the same incidents must be idempotent (zero duplicates, zero new indexable IDs).
	newIDs2, err := store.RecordPollSuccess(ctx, "openai", res, 100, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("second poll failed: %v", err)
	}
	if len(newIDs2) != 0 {
		t.Fatalf("expected 0 new indexable IDs on idempotent re-poll, got %v", newIDs2)
	}

	allIncs, _ := store.ListIncidents(ctx, IncidentFilter{Service: "openai", Limit: 20})
	if len(allIncs) != 2 {
		t.Fatalf("expected 2 deduplicated incidents, got %d", len(allIncs))
	}
	indexableIncs, _ := store.ListIncidents(ctx, IncidentFilter{Service: "openai", IndexableOnly: true, Limit: 20})
	if len(indexableIncs) != 1 || indexableIncs[0].ExternalID != "inc-major" {
		t.Fatalf("expected only inc-major indexable, got %+v", indexableIncs)
	}

	rankings, _ := store.GetRankings(ctx, 30, "ai")
	if len(rankings) != 1 || rankings[0].UptimePct >= 100.0 || rankings[0].MTTRMinutes == 0 {
		t.Fatalf("unexpected ranking stats: %+v", rankings)
	}
}

func TestScheduledMaintenanceExcludedFromActiveAndDefaultFeeds(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	_ = store.SyncServices(ctx, []config.ServiceConfig{
		{Slug: "cloudflare", Name: "Cloudflare", Category: "dev", Enabled: true},
	})
	now := time.Now().UTC()
	future := now.Add(7 * 24 * time.Hour)

	_, err := store.RecordPollSuccess(ctx, "cloudflare", &model.PollResult{
		OverallStatus: model.StatusOperational,
		HTTPStatus:    200,
		Incidents: []model.Incident{
			{
				ServiceSlug: "cloudflare",
				ExternalID:  "maint-future",
				Title:       "IAD (Ashburn) planned maintenance",
				Impact:      model.ImpactMaintenance,
				Status:      "scheduled",
				StartedAt:   future,
				IsIndexable: model.ComputeIndexable(model.ImpactMaintenance, 0),
			},
		},
	}, 100, now)
	if err != nil {
		t.Fatalf("RecordPollSuccess failed: %v", err)
	}

	snap, _ := store.GetLiveStatus(ctx)
	if len(snap.ActiveIncidents) != 0 || snap.Services[0].ActiveIncidentCount != 0 {
		t.Fatalf("future scheduled maintenance must not appear as active outage: %+v", snap)
	}
	defaultIncs, _ := store.ListIncidents(ctx, IncidentFilter{Limit: 20})
	if len(defaultIncs) != 0 {
		t.Fatalf("default ListIncidents must exclude maintenance, got %d", len(defaultIncs))
	}
	maintIncs, _ := store.ListIncidents(ctx, IncidentFilter{Impact: model.ImpactMaintenance, Limit: 20})
	if len(maintIncs) != 1 || maintIncs[0].IsIndexable {
		t.Fatalf("explicit maintenance filter should return 1 non-indexable item, got %+v", maintIncs)
	}
	rankings, _ := store.GetRankings(ctx, 90, "dev")
	if len(rankings) != 1 || rankings[0].UptimePct != 100.0 || rankings[0].IncidentCount != 0 {
		t.Fatalf("maintenance must not deduct SLA: %+v", rankings)
	}
}

func TestOverlappingAndSingleComponentSLAWeighting(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	// (a) Two overlapping 60-minute critical outages on a 1-component service deduct <= 60m, never 120m.
	tStart := now.Add(-2 * time.Hour)
	tEnd := tStart.Add(60 * time.Minute)
	overlapIncs := []model.Incident{
		{ExternalID: "c1", Impact: model.ImpactCritical, Status: "resolved", StartedAt: tStart, ResolvedAt: &tEnd, DurationMinutes: 60},
		{ExternalID: "c2", Impact: model.ImpactCritical, Status: "resolved", StartedAt: tStart, ResolvedAt: &tEnd, DurationMinutes: 60},
	}
	_, _, downMins, _ := computeWindowStats(overlapIncs, 1, 30, now)
	if downMins != 60 {
		t.Fatalf("overlapping 60m critical outages must merge to 60m, got %dm", downMins)
	}

	// (b) A 10-day minor incident affecting 1/200 components keeps 90d uptime >= 99.8% and avoids painting non-onset days orange.
	longStart := now.AddDate(0, 0, -10)
	longInc := []model.Incident{
		{
			ExternalID:         "minor-tail",
			Impact:             model.ImpactMinor,
			Status:             "identified",
			StartedAt:          longStart,
			AffectedComponents: []string{"Workers Event Subscriptions"},
		},
	}
	up90, _, _, _ := computeWindowStats(longInc, 200, 90, now)
	if up90 < 99.8 {
		t.Fatalf("1/200 component 10d minor ticket should keep 90d uptime >= 99.8%%, got %.3f%%", up90)
	}
	rollups := computeDailyRollupsFromIncidents(longInc, 200, 30, now)
	orangeDays := 0
	for _, r := range rollups {
		if r.WorstImpact != model.ImpactNone {
			orangeDays++
		}
	}
	if orangeDays > 1 {
		t.Fatalf("expected only onset day marked orange for 1/200 minor ticket, got %d orange days", orangeDays)
	}
}
