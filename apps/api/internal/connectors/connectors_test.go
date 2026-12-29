package connectors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"statustape/internal/config"
	"statustape/internal/httpfetch"
	"statustape/internal/model"
)

func TestStatuspageV2Fetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/summary.json":
			_, _ = w.Write([]byte(`{
				"page":{"name":"OpenAI","url":"https://status.openai.com/"},
				"status":{"indicator":"major","description":"Partial System Outage"},
				"components":[
					{"id":"g1","name":"API","group":true,"position":0},
					{"id":"c1","name":"Chat Completions","status":"partial_outage","group":false,"group_id":"g1","position":1}
				],
				"incidents":[]
			}`))
		case "/api/v2/incidents.json":
			_, _ = w.Write([]byte(`{
				"incidents":[{
					"id":"inc-1",
					"name":"Elevated 503 errors",
					"status":"resolved",
					"impact":"major",
					"created_at":"2026-12-28T10:00:00Z",
					"resolved_at":"2026-12-28T10:45:00Z",
					"components":[{"id":"c1","name":"Chat Completions"}],
					"incident_updates":[{"id":"u1","status":"resolved","body":"<p>Fixed <script>alert(1)</script>now.</p>","created_at":"2026-12-28T10:45:00Z"}]
				}]
			}`))
		}
	}))
	defer srv.Close()

	c := NewStatuspageV2(httpfetch.NewWithHTTPClient(srv.Client(), httpfetch.RelayConfig{}))
	res, err := c.Fetch(context.Background(), config.ServiceConfig{
		Slug:        "openai",
		EndpointURL: srv.URL + "/api/v2/summary.json",
		OfficialURL: "https://status.openai.com/",
		RelayMode:   "none",
	})
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if res.OverallStatus != model.StatusPartialOutage {
		t.Fatalf("overall=%q, want partial_outage", res.OverallStatus)
	}
	if len(res.Components) != 1 || res.Components[0].GroupName != "API" {
		t.Fatalf("unexpected components: %+v", res.Components)
	}
	if len(res.Incidents) != 1 || res.Incidents[0].DurationMinutes != 45 || !res.Incidents[0].IsIndexable {
		t.Fatalf("unexpected incidents: %+v", res.Incidents)
	}
	if strings.Contains(res.Incidents[0].Summary, "alert") || strings.Contains(res.Incidents[0].Summary, "<") {
		t.Fatalf("XSS leaked into summary: %q", res.Incidents[0].Summary)
	}
}

func TestGCPIncidentsFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"id":"gcp-1",
				"begin":"2026-12-28T08:00:00+00:00",
				"end":"",
				"external_desc":"Vertex AI Gemini latency",
				"severity":"high",
				"status_impact":"SERVICE_DISRUPTION",
				"uri":"incidents/gcp-1",
				"affected_products":[{"title":"Vertex AI Gemini"}],
				"updates":[{"when":"2026-12-28T08:10:00+00:00","text":"Investigating elevated latency."}]
			},
			{
				"id":"gcp-unrelated",
				"begin":"2026-12-28T08:00:00+00:00",
				"end":"2026-12-28T08:30:00+00:00",
				"external_desc":"Other product",
				"affected_products":[{"title":"Some Unrelated Tool"}]
			}
		]`))
	}))
	defer srv.Close()

	c := NewGCPIncidents(httpfetch.NewWithHTTPClient(srv.Client(), httpfetch.RelayConfig{}))
	res, err := c.Fetch(context.Background(), config.ServiceConfig{
		Slug:        "gcp-gemini",
		EndpointURL: srv.URL + "/incidents.json",
		OfficialURL: "https://status.cloud.google.com/",
	})
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if res.OverallStatus != model.StatusPartialOutage {
		t.Fatalf("overall=%q, want partial_outage", res.OverallStatus)
	}
	if len(res.Incidents) != 2 || res.Incidents[0].ExternalID != "gcp-1" {
		t.Fatalf("expected 2 recent GCP incidents starting with gcp-1, got %+v", res.Incidents)
	}
}

func TestXAIStatusFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"updated_at":"2026-12-29T02:00:00Z","overall":{"status":"available"},"products":[{"id":"api","name":"Grok API","status":"available","components":[{"id":"c1","name":"Chat","status":"available"}]}]}`))
		case "/api/incidents":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"incidents":[]}`))
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>xAI</title><item><title>Grok API degraded</title><link>https://status.x.ai/ps_1</link><guid>ps_1</guid><pubDate>Mon, 28 Dec 2026 13:00:00 GMT</pubDate><description><![CDATA[<p>Status: RESOLVED</p><p>Resolved: Mon, 28 Dec 2026 14:30:00 GMT</p><p>Fixed.</p>]]></description><category>outage</category><category>resolved</category></item></channel></rss>`))
		}
	}))
	defer srv.Close()

	c := NewXAIStatus(httpfetch.NewWithHTTPClient(srv.Client(), httpfetch.RelayConfig{}))
	res, err := c.Fetch(context.Background(), config.ServiceConfig{
		Slug:         "xai",
		EndpointURL:  srv.URL + "/api/status",
		IncidentsURL: srv.URL + "/api/incidents",
		OfficialURL:  srv.URL + "/",
	})
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if res.OverallStatus != model.StatusOperational || len(res.Components) != 1 {
		t.Fatalf("unexpected xai result: %+v", res)
	}
	if len(res.Incidents) != 1 || res.Incidents[0].DurationMinutes != 90 || res.Incidents[0].Impact != model.ImpactMajor {
		t.Fatalf("expected 1 parsed RSS incident (90m, major), got %+v", res.Incidents)
	}
}

func TestAWSRSSFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		if strings.HasSuffix(r.URL.Path, "ec2-us-east-1.rss") {
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>EC2</title><item><title>Increased API Error Rates</title><guid>aws-1</guid><pubDate>Mon, 28 Dec 2026 18:00:00 +0000</pubDate><description>Investigating EC2 launch errors</description></item></channel></rss>`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "all.rss") {
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>AWS All</title><item><title>[Resolved] Amazon Connect EU-CENTRAL-1</title><guid>aws-all-1</guid><pubDate>Mon, 28 Dec 2026 09:07:11 PST</pubDate><description>Service is operating normally.</description></item></channel></rss>`))
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>OK</title></channel></rss>`))
	}))
	defer srv.Close()

	c := NewAWSRSS(httpfetch.NewWithHTTPClient(srv.Client(), httpfetch.RelayConfig{}))
	res, err := c.Fetch(context.Background(), config.ServiceConfig{
		Slug:        "aws",
		EndpointURL: srv.URL + "/",
		OfficialURL: "https://health.aws.amazon.com/health/status",
	})
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if res.OverallStatus != model.StatusPartialOutage || len(res.Incidents) != 2 {
		t.Fatalf("unexpected aws result: overall=%q incidents=%d", res.OverallStatus, len(res.Incidents))
	}
}
