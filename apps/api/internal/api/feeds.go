package api

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"statustape/internal/db"
	"statustape/internal/model"
)

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	LastBuildDate string    `xml:"lastBuildDate"`
	Items         []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Category    string `xml:"category,omitempty"`
	Description string `xml:"description"`
}

type atomFeed struct {
	XMLName  xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title    string      `xml:"title"`
	Subtitle string      `xml:"subtitle"`
	ID       string      `xml:"id"`
	Updated  string      `xml:"updated"`
	Entries  []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title   string   `xml:"title"`
	ID      string   `xml:"id"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
	Summary string   `xml:"summary"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}

func (s *Server) collectFeedIncidents(r *http.Request) ([]model.Incident, string) {
	q := r.URL.Query()
	lang := strings.ToLower(strings.TrimSpace(q.Get("lang")))
	prefix := localePrefix(lang)
	minImp := strings.ToLower(strings.TrimSpace(q.Get("min_impact")))
	minSev := model.ImpactSeverity(minImp)

	incs, err := s.store.ListIncidents(r.Context(), db.IncidentFilter{
		Service:  strings.TrimSpace(q.Get("service")),
		Category: strings.TrimSpace(q.Get("category")),
		Days:     30,
		Limit:    60,
	})
	if err != nil {
		return nil, prefix
	}
	var filtered []model.Incident
	for _, inc := range incs {
		if minSev > 0 && model.ImpactSeverity(inc.Impact) < minSev {
			continue
		}
		filtered = append(filtered, inc)
	}
	return filtered, prefix
}

func (s *Server) handleRSSFeed(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	incs, prefix := s.collectFeedIncidents(r)
	now := time.Now().UTC()

	doc := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:         "StatusTape — AI & Developer Infrastructure Incidents",
			Link:          origin + prefix + "/",
			Description:   "Real-time outage and incident stream across OpenAI, Anthropic, GCP/Gemini, Cursor, xAI, GitHub, Cloudflare, AWS, Stripe, and more.",
			LastBuildDate: now.Format(time.RFC1123Z),
		},
	}
	for _, inc := range incs {
		link := fmt.Sprintf("%s%s/status/%s/", origin, prefix, inc.ServiceSlug)
		if inc.IsIndexable {
			link = fmt.Sprintf("%s%s/incident/%s/%d/", origin, prefix, inc.ServiceSlug, inc.ID)
		}
		doc.Channel.Items = append(doc.Channel.Items, rssItem{
			Title:       fmt.Sprintf("[%s / %s] %s: %s", strings.ToUpper(inc.Impact), inc.Status, inc.ServiceName, inc.Title),
			Link:        link,
			GUID:        fmt.Sprintf("statustape:%s:%d", inc.ServiceSlug, inc.ID),
			PubDate:     inc.StartedAt.UTC().Format(time.RFC1123Z),
			Category:    inc.Category,
			Description: inc.Summary,
		})
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(doc)
}

func (s *Server) handleAtomFeed(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	incs, prefix := s.collectFeedIncidents(r)
	updated := time.Now().UTC()
	if len(incs) > 0 {
		updated = incs[0].UpdatedAt.UTC()
	}

	feed := atomFeed{
		Title:    "StatusTape — AI & Developer Infrastructure Incidents",
		Subtitle: "Verified official outages, degradations, and permanent SLA incident archive.",
		ID:       origin + "/atom.xml",
		Updated:  updated.Format(time.RFC3339),
	}
	for _, inc := range incs {
		link := fmt.Sprintf("%s%s/status/%s/", origin, prefix, inc.ServiceSlug)
		if inc.IsIndexable {
			link = fmt.Sprintf("%s%s/incident/%s/%d/", origin, prefix, inc.ServiceSlug, inc.ID)
		}
		feed.Entries = append(feed.Entries, atomEntry{
			Title:   fmt.Sprintf("[%s] %s — %s", strings.ToUpper(inc.Impact), inc.ServiceName, inc.Title),
			ID:      fmt.Sprintf("urn:statustape:%s:%d", inc.ServiceSlug, inc.ID),
			Updated: inc.UpdatedAt.UTC().Format(time.RFC3339),
			Link:    atomLink{Href: link, Rel: "alternate"},
			Summary: inc.Summary,
		})
	}
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(feed)
}

func (s *Server) handleLLMsTxt(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	snap, _ := s.getLiveStatusCached(r.Context())

	var b strings.Builder
	b.WriteString("# StatusTape\n\n")
	b.WriteString("> Free, read-only, 7-locale (en, zh, ru, ja, ko, es, de) live status radar and permanent incident/SLA archive for AI & developer infrastructure.\n\n")
	if snap != nil {
		b.WriteString(fmt.Sprintf("- Monitored services: %d (%d operational, %d degraded/outage, %d unknown)\n",
			snap.TotalServices, snap.Operational, snap.DegradedOrDown, snap.Unknown))
		b.WriteString(fmt.Sprintf("- Active incidents: %d\n\n", len(snap.ActiveIncidents)))
	}
	b.WriteString("## Core Pages\n")
	b.WriteString(fmt.Sprintf("- [Global Status Overview](%s/)\n", origin))
	b.WriteString(fmt.Sprintf("- [SLA & MTTR Rankings](%s/rankings/)\n", origin))
	b.WriteString(fmt.Sprintf("- [Side-by-Side Service Compare](%s/compare/)\n", origin))
	b.WriteString(fmt.Sprintf("- [Claude 529 Overloaded vs 429 Diagnostics](%s/errors/claude-529-overloaded/)\n", origin))
	b.WriteString(fmt.Sprintf("- [OpenAI 429 vs 500 Diagnostics](%s/errors/openai-429-rate-limit/)\n", origin))
	b.WriteString(fmt.Sprintf("- [Cloudflare 520/522/524 Curl Diagnostics](%s/errors/cloudflare-520-522-524/)\n", origin))
	b.WriteString(fmt.Sprintf("- [MCP & RSS Integration Guide](%s/mcp-guide/)\n", origin))
	b.WriteString(fmt.Sprintf("- [About & Methodology](%s/about/)\n\n", origin))

	b.WriteString("## Machine-Readable Endpoints\n")
	b.WriteString(fmt.Sprintf("- Live Status Snapshot (<10 KB, 30s cache): %s/api/v1/live-status.json\n", origin))
	b.WriteString(fmt.Sprintf("- Full Catalog & 90d SLA Index: %s/llms-full.txt (supports ?lang=en|zh|ru|ja|ko|es|de)\n", origin))
	b.WriteString(fmt.Sprintf("- Markdown Views: Send `Accept: text/markdown` or append `.md` (e.g. %s/index.md, %s/status/openai.md, %s/rankings.md)\n", origin, origin, origin))
	b.WriteString(fmt.Sprintf("- Streamable HTTP MCP (read-only, no key): %s/mcp (Server Card: %s/mcp/server-card)\n", origin, origin))
	b.WriteString(fmt.Sprintf("- RSS 2.0 / Atom 1.0 Incident Feeds: %s/rss.xml · %s/atom.xml\n", origin, origin))
	b.WriteString(fmt.Sprintf("- Multilingual Sitemap Index (7 locales): %s/sitemap.xml\n", origin))

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handleLLMsFullTxt(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	lang := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	prefix := localePrefix(lang)

	snap, _ := s.getLiveStatusCached(r.Context())
	svcs, _ := s.store.ListServices(r.Context(), "", "")

	var b strings.Builder
	b.WriteString("# StatusTape — Full Live Status & 90-Day SLA Index\n\n")
	b.WriteString(fmt.Sprintf("> Summary guide: %s/llms.txt | Live JSON: %s/api/v1/live-status.json\n\n", origin, origin))
	if snap != nil && len(snap.ActiveIncidents) > 0 {
		b.WriteString("## Active Incidents\n")
		for _, inc := range snap.ActiveIncidents {
			b.WriteString(fmt.Sprintf("- **%s** (%s / %s): %s — started %s\n",
				inc.ServiceName, inc.Impact, inc.Status, inc.Title, inc.StartedAt.UTC().Format(time.RFC3339)))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Monitored Services (26 Official Status Sources)\n\n")
	b.WriteString("| Service | Category | Status | 30d Uptime | 90d Uptime | 90d Incidents | 90d MTTR | Status Page |\n")
	b.WriteString("| --- | --- | --- | ---: | ---: | ---: | ---: | --- |\n")
	for _, svc := range svcs {
		b.WriteString(fmt.Sprintf("| [%s](%s%s/status/%s/) | %s | `%s` | %.3f%% | %.3f%% | %d | %dm | %s |\n",
			svc.Name, origin, prefix, svc.Slug, svc.Category, svc.OverallStatus,
			svc.Uptime30d, svc.Uptime90d, svc.Incidents90d, svc.MTTRMinutes90d, svc.OfficialURL))
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=120")
	_, _ = w.Write([]byte(b.String()))
}

func localePrefix(lang string) string {
	for _, loc := range supportedLocales {
		if lang == loc && loc != "en" {
			return "/" + loc
		}
	}
	return ""
}
