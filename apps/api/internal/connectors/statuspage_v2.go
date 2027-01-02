package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"statustape/internal/config"
	"statustape/internal/httpfetch"
	"statustape/internal/model"
)

type StatuspageV2 struct {
	client *httpfetch.Client
}

func NewStatuspageV2(client *httpfetch.Client) *StatuspageV2 {
	return &StatuspageV2{client: client}
}

type spSummary struct {
	Page struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"page"`
	Status struct {
		Indicator   string `json:"indicator"`
		Description string `json:"description"`
	} `json:"status"`
	Components            []spComponent `json:"components"`
	Incidents             []spIncident  `json:"incidents"`
	ScheduledMaintenances []spIncident  `json:"scheduled_maintenances"`
}

type spIncidentsResp struct {
	Incidents []spIncident `json:"incidents"`
}

type spComponent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Position  int    `json:"position"`
	Group     bool   `json:"group"`
	GroupID   string `json:"group_id"`
	UpdatedAt string `json:"updated_at"`
}

type spIncident struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Status          string             `json:"status"`
	Impact          string             `json:"impact"`
	Shortlink       string             `json:"shortlink"`
	StartedAt       string             `json:"started_at"`
	ScheduledFor    string             `json:"scheduled_for"`
	ScheduledUntil  string             `json:"scheduled_until"`
	CreatedAt       string             `json:"created_at"`
	ResolvedAt      string             `json:"resolved_at"`
	UpdatedAt       string             `json:"updated_at"`
	Components      []spComponent      `json:"components"`
	IncidentUpdates []spIncidentUpdate `json:"incident_updates"`
}

type spIncidentUpdate struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	DisplayAt string `json:"display_at"`
}

func (c *StatuspageV2) Fetch(ctx context.Context, svc config.ServiceConfig) (*model.PollResult, error) {
	resp, err := c.client.Get(ctx, svc.EndpointURL, svc.RelayMode)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("statuspage_v2 %s HTTP %d", svc.Slug, resp.StatusCode)
	}

	var sum spSummary
	if err := json.Unmarshal(resp.Body, &sum); err != nil {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("decode summary %s: %w", svc.Slug, err)
	}

	now := time.Now().UTC()
	groupNames := make(map[string]string)
	for _, comp := range sum.Components {
		if comp.Group && comp.ID != "" {
			groupNames[comp.ID] = strings.TrimSpace(comp.Name)
		}
	}

	components := make([]model.Component, 0, len(sum.Components))
	for i, comp := range sum.Components {
		if comp.Group {
			continue
		}
		key := strings.TrimSpace(comp.ID)
		if key == "" {
			key = fmt.Sprintf("comp-%d", i)
		}
		upd := parseTimeAny(comp.UpdatedAt, now)
		components = append(components, model.Component{
			ServiceSlug:  svc.Slug,
			ComponentKey: key,
			Name:         strings.TrimSpace(comp.Name),
			GroupName:    groupNames[comp.GroupID],
			Status:       model.NormalizeComponentStatus(comp.Status),
			Position:     comp.Position,
			UpdatedAt:    upd,
		})
	}

	// Merge summary incidents with /api/v2/incidents.json (non-fatal if historical endpoint fails)
	incMap := make(map[string]spIncident)
	for _, in := range sum.Incidents {
		if in.ID != "" {
			incMap[in.ID] = in
		}
	}
	for _, m := range sum.ScheduledMaintenances {
		if m.ID != "" {
			m.Impact = model.ImpactMaintenance
			incMap[m.ID] = m
		}
	}

	incURL := strings.TrimSpace(svc.IncidentsURL)
	if incURL == "" && strings.HasSuffix(svc.EndpointURL, "/summary.json") {
		incURL = strings.TrimSuffix(svc.EndpointURL, "/summary.json") + "/incidents.json"
	}
	if incURL != "" {
		incCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		incResp, incErr := c.client.Get(incCtx, incURL, svc.RelayMode)
		cancel()
		if incErr == nil && incResp.StatusCode == 200 {
			var hist spIncidentsResp
			if json.Unmarshal(incResp.Body, &hist) == nil {
				for _, in := range hist.Incidents {
					if in.ID != "" {
						incMap[in.ID] = in
					}
				}
			}
		}
	}

	incidents := make([]model.Incident, 0, len(incMap))
	for _, raw := range incMap {
		incidents = append(incidents, convertSPIncident(svc, raw, now))
	}

	overall := mapIndicatorToStatus(sum.Status.Indicator)
	// If indicator is missing/unknown, derive from worst component status.
	if overall == model.StatusUnknown && len(components) > 0 {
		overall = model.StatusOperational
		for _, comp := range components {
			if model.StatusSeverity(comp.Status) > model.StatusSeverity(overall) {
				overall = comp.Status
			}
		}
	}

	desc := model.SanitizeText(sum.Status.Description, 240)
	return &model.PollResult{
		OverallStatus:     overall,
		StatusDescription: desc,
		HTTPStatus:        resp.StatusCode,
		UsedRelayFallback: resp.ViaRelay == "cf_worker_fallback",
		Components:        components,
		Incidents:         incidents,
	}, nil
}

func convertSPIncident(svc config.ServiceConfig, raw spIncident, now time.Time) model.Incident {
	startedRaw := raw.StartedAt
	if strings.TrimSpace(startedRaw) == "" && strings.TrimSpace(raw.ScheduledFor) != "" {
		startedRaw = raw.ScheduledFor
	}
	started := parseTimeAny(startedRaw, parseTimeAny(raw.CreatedAt, now))
	updated := parseTimeAny(raw.UpdatedAt, started)
	var resolvedPtr *time.Time
	if r := parseTimeAny(raw.ResolvedAt, time.Time{}); !r.IsZero() {
		resolvedPtr = &r
	}
	status := model.NormalizeIncidentStatus(raw.Status)
	impact := model.NormalizeImpact(raw.Impact)
	if impact == model.ImpactMaintenance && resolvedPtr == nil && status == "resolved" && strings.TrimSpace(raw.ScheduledUntil) != "" {
		if r := parseTimeAny(raw.ScheduledUntil, time.Time{}); !r.IsZero() {
			resolvedPtr = &r
		}
	}

	dur := 0
	if resolvedPtr != nil && resolvedPtr.After(started) {
		dur = int(math.Round(resolvedPtr.Sub(started).Minutes()))
	} else if status != "resolved" && status != "postmortem" && status != "scheduled" && !started.After(now) && now.After(started) {
		dur = int(math.Round(now.Sub(started).Minutes()))
	}

	affected := make([]string, 0, len(raw.Components))
	seenComp := make(map[string]bool)
	for _, c := range raw.Components {
		name := strings.TrimSpace(c.Name)
		if name != "" && !seenComp[name] {
			seenComp[name] = true
			affected = append(affected, name)
		}
	}

	updates := make([]model.IncidentUpdate, 0, len(raw.IncidentUpdates))
	for idx, u := range raw.IncidentUpdates {
		uid := strings.TrimSpace(u.ID)
		if uid == "" {
			uid = fmt.Sprintf("%s-u%d", raw.ID, idx)
		}
		ts := parseTimeAny(u.CreatedAt, parseTimeAny(u.DisplayAt, updated))
		updates = append(updates, model.IncidentUpdate{
			ExternalUpdateID: uid,
			Status:           model.NormalizeIncidentStatus(u.Status),
			Body:             model.SanitizeText(u.Body, 2000),
			CreatedAt:        ts,
		})
	}

	summary := ""
	if len(updates) > 0 {
		summary = model.SanitizeText(updates[0].Body, 360)
	}
	link := strings.TrimSpace(raw.Shortlink)
	if link == "" {
		link = svc.OfficialURL
	}

	return model.Incident{
		ServiceSlug:        svc.Slug,
		ExternalID:         strings.TrimSpace(raw.ID),
		Title:              model.SanitizeText(raw.Name, 240),
		Impact:             impact,
		Status:             status,
		StartedAt:          started,
		ResolvedAt:         resolvedPtr,
		DurationMinutes:    dur,
		AffectedComponents: affected,
		OfficialURL:        link,
		Summary:            summary,
		IsIndexable:        model.ComputeIndexable(impact, dur),
		UpdatedAt:          updated,
		Updates:            updates,
	}
}

func mapIndicatorToStatus(ind string) string {
	switch strings.ToLower(strings.TrimSpace(ind)) {
	case "none":
		return model.StatusOperational
	case "minor":
		return model.StatusDegraded
	case "major":
		return model.StatusPartialOutage
	case "critical":
		return model.StatusMajorOutage
	case "maintenance":
		return model.StatusMaintenance
	default:
		return model.StatusUnknown
	}
}

func parseTimeAny(raw string, fallback time.Time) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	repl := map[string]string{
		" PST": " -0800",
		" PDT": " -0700",
		" EST": " -0500",
		" EDT": " -0400",
		" CST": " -0600",
		" CDT": " -0500",
		" GMT": " +0000",
		" UTC": " +0000",
	}
	for suf, off := range repl {
		if strings.HasSuffix(s, suf) {
			s = strings.TrimSuffix(s, suf) + off
			break
		}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z",
		time.RFC1123Z,
		time.RFC1123,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return fallback
}
