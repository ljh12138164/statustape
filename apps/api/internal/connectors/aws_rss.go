package connectors

import (
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"strings"
	"time"

	"statustape/internal/config"
	"statustape/internal/httpfetch"
	"statustape/internal/model"
)

type AWSRSS struct {
	client *httpfetch.Client
}

func NewAWSRSS(client *httpfetch.Client) *AWSRSS {
	return &AWSRSS{client: client}
}

type awsFeedSpec struct {
	key       string
	name      string
	group     string
	feedFile  string
}

var curatedAWSFeeds = []awsFeedSpec{
	{"ec2-us-east-1", "EC2 (US-East-1 N. Virginia)", "US-East", "ec2-us-east-1.rss"},
	{"s3-us-east-1", "S3 (US-East-1 N. Virginia)", "US-East", "s3-us-east-1.rss"},
	{"lambda-us-east-1", "Lambda (US-East-1)", "US-East", "lambda-us-east-1.rss"},
	{"rds-us-east-1", "RDS (US-East-1)", "US-East", "rds-us-east-1.rss"},
	{"bedrock-us-east-1", "Amazon Bedrock (US-East-1)", "AI & Edge", "bedrock-us-east-1.rss"},
	{"cloudfront", "CloudFront (Global)", "AI & Edge", "cloudfront.rss"},
	{"ec2-eu-west-1", "EC2 (EU-West-1 Ireland)", "Europe", "ec2-eu-west-1.rss"},
	{"ec2-ap-northeast-1", "EC2 (AP-Northeast-1 Tokyo)", "Asia Pacific", "ec2-ap-northeast-1.rss"},
}

type rssDoc struct {
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
}

func (a *AWSRSS) Fetch(ctx context.Context, svc config.ServiceConfig) (*model.PollResult, error) {
	base := strings.TrimRight(svc.EndpointURL, "/") + "/"
	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -90)

	components := make([]model.Component, 0, len(curatedAWSFeeds))
	incidents := make([]model.Incident, 0, 32)
	seenInc := make(map[string]bool)
	overall := model.StatusOperational
	okFeeds := 0
	lastHTTP := 0
	usedFallback := false

	for idx, spec := range curatedAWSFeeds {
		if idx > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		}
		resp, err := a.client.Get(ctx, base+spec.feedFile, svc.RelayMode)
		if err != nil || resp.StatusCode != 200 {
			if resp != nil {
				lastHTTP = resp.StatusCode
		if resp.ViaRelay == "cf_worker_fallback" {
			usedFallback = true
		}
			}
			components = append(components, model.Component{
				ServiceSlug:  svc.Slug,
				ComponentKey: spec.key,
				Name:         spec.name,
				GroupName:    spec.group,
				Status:       model.StatusUnknown,
				Position:     idx,
				UpdatedAt:    now,
			})
			continue
		}
		lastHTTP = resp.StatusCode
		if resp.ViaRelay == "cf_worker_fallback" {
			usedFallback = true
		}

		var doc rssDoc
		if err := xml.Unmarshal(resp.Body, &doc); err != nil {
			continue
		}
		okFeeds++

		compSt := model.StatusOperational
		for itemIdx, it := range doc.Channel.Items {
			pub := parseTimeAny(it.PubDate, now)
			if pub.Before(cutoff) {
				continue
			}
			title := model.SanitizeText(it.Title, 240)
			body := model.SanitizeText(it.Description, 2000)
			low := strings.ToLower(title + " " + body)
			resolved := strings.Contains(low, "[resolved]") ||
				strings.Contains(low, "service is operating normally") ||
				strings.Contains(low, "issue has been resolved")

			incStatus := "investigating"
			var resolvedPtr *time.Time
			if resolved {
				incStatus = "resolved"
				resolvedPtr = &pub
			} else {
				compSt = model.StatusPartialOutage
				if model.StatusSeverity(compSt) > model.StatusSeverity(overall) {
					overall = compSt
				}
			}

			impact := model.ImpactMinor
			if strings.Contains(low, "disruption") || strings.Contains(low, "outage") || strings.Contains(low, "increased error") {
				impact = model.ImpactMajor
			}
			guid := strings.TrimSpace(it.GUID)
			if guid == "" {
				guid = fmt.Sprintf("%s-%d-%d", spec.key, pub.Unix(), itemIdx)
			}
			if seenInc[guid] {
				continue
			}
			seenInc[guid] = true
			dur := 0
			if !resolved && now.After(pub) {
				dur = int(math.Round(now.Sub(pub).Minutes()))
			}
			link := strings.TrimSpace(it.Link)
			if link == "" {
				link = svc.OfficialURL
			}
			incidents = append(incidents, model.Incident{
				ServiceSlug:        svc.Slug,
				ExternalID:         guid,
				Title:              title,
				Impact:             impact,
				Status:             incStatus,
				StartedAt:          pub,
				ResolvedAt:         resolvedPtr,
				DurationMinutes:    dur,
				AffectedComponents: []string{spec.name},
				OfficialURL:        link,
				Summary:            model.SanitizeText(body, 360),
				IsIndexable:        model.ComputeIndexable(impact, dur),
				UpdatedAt:          pub,
				Updates: []model.IncidentUpdate{{
					ExternalUpdateID: guid + "-0",
					Status:           incStatus,
					Body:             body,
					CreatedAt:        pub,
				}},
			})
		}

		components = append(components, model.Component{
			ServiceSlug:  svc.Slug,
			ComponentKey: spec.key,
			Name:         spec.name,
			GroupName:    spec.group,
			Status:       compSt,
			Position:     idx,
			UpdatedAt:    now,
		})
	}

	// Also pull global AWS incident RSS (all.rss) so recent multi-region events appear
	if allResp, allErr := a.client.Get(ctx, base+"all.rss", svc.RelayMode); allErr == nil && allResp.StatusCode == 200 {
		var allDoc rssDoc
		if xml.Unmarshal(allResp.Body, &allDoc) == nil {
			for itemIdx, it := range allDoc.Channel.Items {
				if len(incidents) >= 50 {
					break
				}
				pub := parseTimeAny(it.PubDate, now)
				if pub.Before(cutoff) {
					continue
				}
				guid := strings.TrimSpace(it.GUID)
				if guid == "" {
					guid = fmt.Sprintf("aws-all-%d-%d", pub.Unix(), itemIdx)
				}
				if seenInc[guid] {
					continue
				}
				seenInc[guid] = true
				title := model.SanitizeText(it.Title, 240)
				body := model.SanitizeText(it.Description, 2000)
				low := strings.ToLower(title + " " + body)
				resolved := strings.Contains(low, "[resolved]") ||
					strings.Contains(low, "service is operating normally") ||
					strings.Contains(low, "issue has been resolved")
				incStatus := "investigating"
				var resolvedPtr *time.Time
				if resolved {
					incStatus = "resolved"
					resolvedPtr = &pub
				}
				impact := model.ImpactMinor
				if strings.Contains(low, "disruption") || strings.Contains(low, "outage") || strings.Contains(low, "increased error") {
					impact = model.ImpactMajor
				}
				dur := 0
				if !resolved && now.After(pub) {
					dur = int(math.Round(now.Sub(pub).Minutes()))
				}
				link := strings.TrimSpace(it.Link)
				if link == "" {
					link = svc.OfficialURL
				}
				incidents = append(incidents, model.Incident{
					ServiceSlug:        svc.Slug,
					ExternalID:         guid,
					Title:              title,
					Impact:             impact,
					Status:             incStatus,
					StartedAt:          pub,
					ResolvedAt:         resolvedPtr,
					DurationMinutes:    dur,
					AffectedComponents: []string{"AWS"},
					OfficialURL:        link,
					Summary:            model.SanitizeText(body, 360),
					IsIndexable:        model.ComputeIndexable(impact, dur),
					UpdatedAt:          pub,
					Updates: []model.IncidentUpdate{{
						ExternalUpdateID: guid + "-0",
						Status:           incStatus,
						Body:             body,
						CreatedAt:        pub,
					}},
				})
			}
		}
	}

	if okFeeds == 0 {
		return &model.PollResult{HTTPStatus: lastHTTP}, fmt.Errorf("aws_rss: all %d feeds failed", len(curatedAWSFeeds))
	}

	desc := fmt.Sprintf("AWS core regions operational (%d/%d feeds verified)", okFeeds, len(curatedAWSFeeds))
	if overall != model.StatusOperational {
		desc = "Active AWS service event detected"
	}
	return &model.PollResult{
		OverallStatus:     overall,
		StatusDescription: desc,
		HTTPStatus:        200,
		UsedRelayFallback: usedFallback,
		Components:        components,
		Incidents:         incidents,
	}, nil
}
