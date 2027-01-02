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

type GCPIncidents struct {
	client *httpfetch.Client
}

func NewGCPIncidents(client *httpfetch.Client) *GCPIncidents {
	return &GCPIncidents{client: client}
}

type gcpIncident struct {
	ID           string `json:"id"`
	Begin        string `json:"begin"`
	Created      string `json:"created"`
	End          string `json:"end"`
	Modified     string `json:"modified"`
	ExternalDesc string `json:"external_desc"`
	ServiceName  string `json:"service_name"`
	Severity     string `json:"severity"`
	StatusImpact string `json:"status_impact"`
	URI          string `json:"uri"`
	Affected     []struct {
		Title string `json:"title"`
		ID    string `json:"id"`
	} `json:"affected_products"`
	Updates []struct {
		Created string `json:"created"`
		When    string `json:"when"`
		Text    string `json:"text"`
		Status  string `json:"status"`
	} `json:"updates"`
}

var gcpCoreTracks = []struct {
	key      string
	name     string
	keywords []string
}{
	{"gemini-vertex", "Gemini & Vertex AI", []string{"gemini", "vertex ai", "generative ai"}},
	{"compute-engine", "Google Compute Engine", []string{"compute engine"}},
	{"cloud-run", "Cloud Run", []string{"cloud run"}},
	{"cloud-storage", "Cloud Storage", []string{"cloud storage"}},
	{"gke", "Google Kubernetes Engine", []string{"kubernetes engine", "gke"}},
	{"cloud-sql", "Cloud SQL", []string{"cloud sql"}},
}

func (g *GCPIncidents) Fetch(ctx context.Context, svc config.ServiceConfig) (*model.PollResult, error) {
	resp, err := g.client.Get(ctx, svc.EndpointURL, svc.RelayMode)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("gcp_incidents HTTP %d", resp.StatusCode)
	}

	var list []gcpIncident
	if err := json.Unmarshal(resp.Body, &list); err != nil {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("decode gcp incidents: %w", err)
	}

	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -180)
	compStatus := make(map[string]string, len(gcpCoreTracks))
	for _, tr := range gcpCoreTracks {
		compStatus[tr.key] = model.StatusOperational
	}

	overall := model.StatusOperational
	incidents := make([]model.Incident, 0, 32)

	for _, raw := range list {
		if raw.ID == "" {
			continue
		}
		started := parseTimeAny(raw.Begin, parseTimeAny(raw.Created, now))
		if started.Before(cutoff) && strings.TrimSpace(raw.End) != "" {
			continue
		}

		matchedKeys, matchedNames := matchGCPProducts(raw)
		if len(matchedKeys) == 0 {
			if started.Before(now.AddDate(0, 0, -90)) {
				continue
			}
			svcName := strings.TrimSpace(raw.ServiceName)
			if svcName == "" && len(raw.Affected) > 0 {
				svcName = strings.TrimSpace(raw.Affected[0].Title)
			}
			if svcName == "" {
				svcName = "Google Cloud"
			}
			matchedNames = []string{svcName}
		}

		var resolvedPtr *time.Time
		if r := parseTimeAny(raw.End, time.Time{}); !r.IsZero() {
			resolvedPtr = &r
		}
		status := "investigating"
		if resolvedPtr != nil {
			status = "resolved"
		}
		impact := mapGCPImpact(raw.StatusImpact, raw.Severity)
		dur := 0
		if resolvedPtr != nil && resolvedPtr.After(started) {
			dur = int(math.Round(resolvedPtr.Sub(started).Minutes()))
		} else if resolvedPtr == nil && now.After(started) {
			dur = int(math.Round(now.Sub(started).Minutes()))
		}

		if resolvedPtr == nil {
			activeStatus := model.NormalizeComponentStatus(raw.StatusImpact)
			if activeStatus == model.StatusUnknown {
				activeStatus = model.StatusDegraded
			}
			if model.StatusSeverity(activeStatus) > model.StatusSeverity(overall) {
				overall = activeStatus
			}
			for _, k := range matchedKeys {
				if model.StatusSeverity(activeStatus) > model.StatusSeverity(compStatus[k]) {
					compStatus[k] = activeStatus
				}
			}
		}

		updates := make([]model.IncidentUpdate, 0, len(raw.Updates))
		for idx, u := range raw.Updates {
			ts := parseTimeAny(u.When, parseTimeAny(u.Created, started))
			st := model.NormalizeIncidentStatus(u.Status)
			if resolvedPtr != nil && idx == 0 {
				st = "resolved"
			}
			updates = append(updates, model.IncidentUpdate{
				ExternalUpdateID: fmt.Sprintf("%s-u%d", raw.ID, idx),
				Status:           st,
				Body:             model.SanitizeText(u.Text, 2000),
				CreatedAt:        ts,
			})
		}

		link := svc.OfficialURL
		if uri := strings.TrimSpace(raw.URI); uri != "" {
			if strings.HasPrefix(uri, "http") {
				link = uri
			} else {
				link = "https://status.cloud.google.com/" + strings.TrimPrefix(uri, "/")
			}
		}
		title := model.SanitizeText(raw.ExternalDesc, 220)
		if title == "" {
			title = strings.TrimSpace(raw.ServiceName) + " incident"
		}
		summary := title
		if len(updates) > 0 && updates[0].Body != "" {
			summary = model.SanitizeText(updates[0].Body, 360)
		}

		incidents = append(incidents, model.Incident{
			ServiceSlug:        svc.Slug,
			ExternalID:         raw.ID,
			Title:              title,
			Impact:             impact,
			Status:             status,
			StartedAt:          started,
			ResolvedAt:         resolvedPtr,
			DurationMinutes:    dur,
			AffectedComponents: matchedNames,
			OfficialURL:        link,
			Summary:            summary,
			IsIndexable:        model.ComputeIndexable(impact, dur),
			UpdatedAt:          parseTimeAny(raw.Modified, started),
			Updates:            updates,
		})
		if len(incidents) >= 60 {
			break
		}
	}

	components := make([]model.Component, 0, len(gcpCoreTracks))
	for i, tr := range gcpCoreTracks {
		components = append(components, model.Component{
			ServiceSlug:  svc.Slug,
			ComponentKey: tr.key,
			Name:         tr.name,
			GroupName:    "Core Services",
			Status:       compStatus[tr.key],
			Position:     i,
			UpdatedAt:    now,
		})
	}

	desc := "All tracked GCP & Gemini services operational"
	if overall != model.StatusOperational {
		desc = "Active GCP / Gemini service disruption"
	}
	return &model.PollResult{
		OverallStatus:     overall,
		StatusDescription: desc,
		HTTPStatus:        resp.StatusCode,
		UsedRelayFallback: resp.ViaRelay == "cf_worker_fallback",
		Components:        components,
		Incidents:         incidents,
	}, nil
}

func matchGCPProducts(raw gcpIncident) ([]string, []string) {
	var corpus strings.Builder
	corpus.WriteString(strings.ToLower(raw.ServiceName))
	for _, p := range raw.Affected {
		corpus.WriteByte(' ')
		corpus.WriteString(strings.ToLower(p.Title))
	}
	text := corpus.String()
	var keys []string
	var names []string
	for _, tr := range gcpCoreTracks {
		for _, kw := range tr.keywords {
			if strings.Contains(text, kw) {
				keys = append(keys, tr.key)
				names = append(names, tr.name)
				break
			}
		}
	}
	return keys, names
}

func mapGCPImpact(statusImpact, severity string) string {
	switch strings.ToUpper(strings.TrimSpace(statusImpact)) {
	case "SERVICE_OUTAGE":
		return model.ImpactCritical
	case "SERVICE_DISRUPTION":
		return model.ImpactMajor
	case "SERVICE_INFORMATION":
		return model.ImpactMinor
	}
	return model.NormalizeImpact(severity)
}
