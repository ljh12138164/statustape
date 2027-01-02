package connectors

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"statustape/internal/config"
	"statustape/internal/httpfetch"
	"statustape/internal/model"
)

type XAIStatus struct {
	client *httpfetch.Client
}

func NewXAIStatus(client *httpfetch.Client) *XAIStatus {
	return &XAIStatus{client: client}
}

type xaiStatusResp struct {
	UpdatedAt string `json:"updated_at"`
	Overall   struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"overall"`
	Products []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Status     string `json:"status"`
		Components []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"components"`
	} `json:"products"`
}

type xaiIncidentsResp struct {
	Incidents []struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Name        string `json:"name"`
		Status      string `json:"status"`
		Impact      string `json:"impact"`
		Severity    string `json:"severity"`
		StartedAt   string `json:"started_at"`
		CreatedAt   string `json:"created_at"`
		ResolvedAt  string `json:"resolved_at"`
		UpdatedAt   string `json:"updated_at"`
		Description string `json:"description"`
		URL         string `json:"url"`
		Updates     []struct {
			ID        string `json:"id"`
			Status    string `json:"status"`
			Body      string `json:"body"`
			Message   string `json:"message"`
			CreatedAt string `json:"created_at"`
		} `json:"updates"`
	} `json:"incidents"`
}

type xaiRSSDoc struct {
	Channel struct {
		Items []struct {
			Title       string   `xml:"title"`
			Link        string   `xml:"link"`
			GUID        string   `xml:"guid"`
			PubDate     string   `xml:"pubDate"`
			Description string   `xml:"description"`
			Categories  []string `xml:"category"`
		} `xml:"item"`
	} `xml:"channel"`
}

var xaiResolvedRe = regexp.MustCompile(`(?i)Resolved:\s*([A-Za-z]{3},\s+\d{1,2}\s+[A-Za-z]{3}\s+\d{4}\s+\d{2}:\d{2}:\d{2}\s+[A-Z0-9+-]+)`)

func (x *XAIStatus) Fetch(ctx context.Context, svc config.ServiceConfig) (*model.PollResult, error) {
	resp, err := x.client.Get(ctx, svc.EndpointURL, svc.RelayMode)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("xai_status HTTP %d", resp.StatusCode)
	}

	var st xaiStatusResp
	if err := json.Unmarshal(resp.Body, &st); err != nil {
		return &model.PollResult{HTTPStatus: resp.StatusCode}, fmt.Errorf("decode xai status: %w", err)
	}

	now := time.Now().UTC()
	upd := parseTimeAny(st.UpdatedAt, now)
	overall := model.NormalizeComponentStatus(st.Overall.Status)
	components := make([]model.Component, 0, 32)
	pos := 0

	for _, prod := range st.Products {
		if len(prod.Components) == 0 {
			components = append(components, model.Component{
				ServiceSlug:  svc.Slug,
				ComponentKey: prod.ID,
				Name:         strings.TrimSpace(prod.Name),
				GroupName:    "xAI",
				Status:       model.NormalizeComponentStatus(prod.Status),
				Position:     pos,
				UpdatedAt:    upd,
			})
			pos++
			continue
		}
		for _, comp := range prod.Components {
			key := comp.ID
			if key == "" {
				key = fmt.Sprintf("%s-%d", prod.ID, pos)
			}
			components = append(components, model.Component{
				ServiceSlug:  svc.Slug,
				ComponentKey: key,
				Name:         strings.TrimSpace(comp.Name),
				GroupName:    strings.TrimSpace(prod.Name),
				Status:       model.NormalizeComponentStatus(comp.Status),
				Position:     pos,
				UpdatedAt:    upd,
			})
			pos++
		}
	}

	incidents := make([]model.Incident, 0, 32)
	seen := make(map[string]bool)

	incURL := strings.TrimSpace(svc.IncidentsURL)
	if incURL != "" {
		incCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		incResp, incErr := x.client.Get(incCtx, incURL, svc.RelayMode)
		cancel()
		if incErr == nil && incResp.StatusCode == 200 {
			var incData xaiIncidentsResp
			if json.Unmarshal(incResp.Body, &incData) == nil {
				for _, raw := range incData.Incidents {
					if raw.ID == "" || seen[raw.ID] {
						continue
					}
					seen[raw.ID] = true
					title := strings.TrimSpace(raw.Title)
					if title == "" {
						title = strings.TrimSpace(raw.Name)
					}
					started := parseTimeAny(raw.StartedAt, parseTimeAny(raw.CreatedAt, now))
					var resolvedPtr *time.Time
					if r := parseTimeAny(raw.ResolvedAt, time.Time{}); !r.IsZero() {
						resolvedPtr = &r
					}
					status := model.NormalizeIncidentStatus(raw.Status)
					impact := model.NormalizeImpact(raw.Impact)
					if impact == model.ImpactNone && raw.Severity != "" {
						impact = model.NormalizeImpact(raw.Severity)
					}
					dur := 0
					if resolvedPtr != nil && resolvedPtr.After(started) {
						dur = int(math.Round(resolvedPtr.Sub(started).Minutes()))
					} else if status != "resolved" && now.After(started) {
						dur = int(math.Round(now.Sub(started).Minutes()))
					}
					updates := make([]model.IncidentUpdate, 0, len(raw.Updates))
					for idx, u := range raw.Updates {
						body := u.Body
						if body == "" {
							body = u.Message
						}
						uid := u.ID
						if uid == "" {
							uid = fmt.Sprintf("%s-u%d", raw.ID, idx)
						}
						updates = append(updates, model.IncidentUpdate{
							ExternalUpdateID: uid,
							Status:           model.NormalizeIncidentStatus(u.Status),
							Body:             model.SanitizeText(body, 2000),
							CreatedAt:        parseTimeAny(u.CreatedAt, started),
						})
					}
					link := strings.TrimSpace(raw.URL)
					if link == "" {
						link = svc.OfficialURL
					}
					incidents = append(incidents, model.Incident{
						ServiceSlug:        svc.Slug,
						ExternalID:         raw.ID,
						Title:              model.SanitizeText(title, 240),
						Impact:             impact,
						Status:             status,
						StartedAt:          started,
						ResolvedAt:         resolvedPtr,
						DurationMinutes:    dur,
						AffectedComponents: []string{"xAI"},
						OfficialURL:        link,
						Summary:            model.SanitizeText(raw.Description, 360),
						IsIndexable:        model.ComputeIndexable(impact, dur),
						UpdatedAt:          parseTimeAny(raw.UpdatedAt, started),
						Updates:            updates,
					})
				}
			}
		}
	}

	// Historical incidents live in xAI's official RSS feed (https://status.x.ai/feed.xml)
	feedURL := strings.TrimRight(strings.TrimSpace(svc.OfficialURL), "/") + "/feed.xml"
	if strings.HasPrefix(feedURL, "http") {
		rssCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rssResp, rssErr := x.client.Get(rssCtx, feedURL, svc.RelayMode)
		cancel()
		if rssErr == nil && rssResp.StatusCode == 200 {
			var doc xaiRSSDoc
			if xml.Unmarshal(rssResp.Body, &doc) == nil {
				cutoff := now.AddDate(0, 0, -180)
				for idx, it := range doc.Channel.Items {
					if len(incidents) >= 50 {
						break
					}
					guid := strings.TrimSpace(it.GUID)
					if guid == "" {
						guid = fmt.Sprintf("xai-rss-%d", idx)
					}
					if seen[guid] {
						continue
					}
					started := parseTimeAny(it.PubDate, now)
					if started.Before(cutoff) {
						continue
					}
					seen[guid] = true

					status := "investigating"
					impact := model.ImpactMinor
					for _, cat := range it.Categories {
						lc := strings.ToLower(strings.TrimSpace(cat))
						switch lc {
						case "resolved", "completed":
							status = "resolved"
						case "outage", "critical", "major":
							impact = model.ImpactMajor
						case "degraded", "minor":
							if impact == model.ImpactNone {
								impact = model.ImpactMinor
							}
						}
					}

					plainBody := model.SanitizeText(it.Description, 2000)
					if strings.Contains(strings.ToLower(plainBody), "status: resolved") {
						status = "resolved"
					}
					var resolvedPtr *time.Time
					if m := xaiResolvedRe.FindStringSubmatch(plainBody); len(m) == 2 {
						if rt := parseTimeAny(m[1], time.Time{}); !rt.IsZero() {
							resolvedPtr = &rt
							status = "resolved"
						}
					}
					if status == "resolved" && resolvedPtr == nil {
						tCopy := started
						resolvedPtr = &tCopy
					}
					dur := 0
					if resolvedPtr != nil && resolvedPtr.After(started) {
						dur = int(math.Round(resolvedPtr.Sub(started).Minutes()))
					} else if status != "resolved" && now.After(started) {
						dur = int(math.Round(now.Sub(started).Minutes()))
					}

					link := strings.TrimSpace(it.Link)
					if link == "" {
						link = svc.OfficialURL
					}
					updatedAt := started
					if resolvedPtr != nil && resolvedPtr.After(updatedAt) {
						updatedAt = *resolvedPtr
					}

					incidents = append(incidents, model.Incident{
						ServiceSlug:        svc.Slug,
						ExternalID:         guid,
						Title:              model.SanitizeText(it.Title, 240),
						Impact:             impact,
						Status:             status,
						StartedAt:          started,
						ResolvedAt:         resolvedPtr,
						DurationMinutes:    dur,
						AffectedComponents: []string{"xAI"},
						OfficialURL:        link,
						Summary:            model.SanitizeText(plainBody, 360),
						IsIndexable:        model.ComputeIndexable(impact, dur),
						UpdatedAt:          updatedAt,
						Updates: []model.IncidentUpdate{{
							ExternalUpdateID: guid + "-0",
							Status:           status,
							Body:             plainBody,
							CreatedAt:        updatedAt,
						}},
					})
				}
			}
		}
	}

	desc := model.SanitizeText(st.Overall.Message, 200)
	if desc == "" {
		if overall == model.StatusOperational {
			desc = "All xAI systems available"
		} else {
			desc = "xAI status: " + overall
		}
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
