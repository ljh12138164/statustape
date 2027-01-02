package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

func wantsMarkdown(r *http.Request) bool {
	acc := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(acc, "text/markdown")
}

func (s *Server) tryServeMarkdown(w http.ResponseWriter, r *http.Request, explicitExt bool) bool {
	p := r.URL.Path
	for _, blocked := range []string{"/api/", "/health", "/mcp", "/rss.xml", "/feed.", "/atom.xml", "/llms", "/sitemap", "/indexnow-key.txt", "/internal/"} {
		if strings.HasPrefix(p, blocked) {
			return false
		}
	}

	clean := strings.TrimPrefix(p, "/")
	if explicitExt {
		clean = strings.TrimSuffix(clean, ".md")
	}
	clean = strings.Trim(clean, "/")

	lang := "en"
	if clean != "" {
		first, rest, hasRest := strings.Cut(clean, "/")
		for _, loc := range supportedLocales {
			if first == loc {
				lang = loc
				if hasRest {
					clean = rest
				} else {
					clean = ""
				}
				break
			}
		}
	}
	if clean == "index" {
		clean = ""
	}
	prefix := localePrefix(lang)
	origin := s.publicOrigin(r)

	switch {
	case clean == "":
		svcs, _ := s.store.ListServices(r.Context(), "", "")
		var b strings.Builder
		b.WriteString("# StatusTape — Live AI & Developer Infrastructure Status\n\n")
		b.WriteString(fmt.Sprintf("Canonical: %s%s/\n\n", origin, prefix))
		b.WriteString("| Service | Category | Status | 90d Uptime | 90d Incidents | Detail |\n")
		b.WriteString("| --- | --- | --- | ---: | ---: | --- |\n")
		for _, svc := range svcs {
			b.WriteString(fmt.Sprintf("| %s | %s | `%s` | %.3f%% | %d | %s%s/status/%s.md |\n",
				svc.Name, svc.Category, svc.OverallStatus, svc.Uptime90d, svc.Incidents90d, origin, prefix, svc.Slug))
		}
		writeMarkdown(w, origin+prefix+"/", b.String())
		return true

	case strings.HasPrefix(clean, "status/"):
		slug := strings.TrimPrefix(clean, "status/")
		detail, err := s.store.GetServiceDetail(r.Context(), slug, 90, 20)
		if err != nil {
			return false
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("# %s Live Status & Incident Archive\n\n", detail.Service.Name))
		b.WriteString(fmt.Sprintf("- Current status: `%s` (%s)\n", detail.Service.OverallStatus, detail.Service.StatusDescription))
		b.WriteString(fmt.Sprintf("- 30d / 90d Uptime: %.3f%% / %.3f%% | 90d Incidents: %d | 90d MTTR: %dm\n",
			detail.Service.Uptime30d, detail.Service.Uptime90d, detail.Service.Incidents90d, detail.Service.MTTRMinutes90d))
		b.WriteString(fmt.Sprintf("- Official Status Page: %s\n\n", detail.Service.OfficialURL))
		if len(detail.Components) > 0 {
			b.WriteString("## Components\n")
			limit := min(25, len(detail.Components))
			for _, c := range detail.Components[:limit] {
				b.WriteString(fmt.Sprintf("- %s: `%s`\n", c.Name, c.Status))
			}
			b.WriteString("\n")
		}
		if len(detail.Incidents) > 0 {
			b.WriteString("## Recent Archived Incidents\n")
			for _, inc := range detail.Incidents {
				b.WriteString(fmt.Sprintf("- **%s** (`%s`, `%s`, %dm) — %s\n",
					inc.Title, inc.Impact, inc.Status, inc.DurationMinutes, inc.StartedAt.UTC().Format(time.RFC3339)))
			}
		}
		writeMarkdown(w, origin+prefix+"/status/"+slug+"/", b.String())
		return true

	case clean == "rankings":
		rows, _ := s.store.GetRankings(r.Context(), 90, "")
		var b strings.Builder
		b.WriteString("# StatusTape — 90-Day SLA & MTTR Rankings\n\n")
		b.WriteString("| Service | Category | 90d Uptime | Incidents | Downtime (m) | Median MTTR (m) |\n")
		b.WriteString("| --- | --- | ---: | ---: | ---: | ---: |\n")
		for _, row := range rows {
			b.WriteString(fmt.Sprintf("| %s | %s | %.3f%% | %d | %d | %d |\n",
				row.ServiceName, row.Category, row.UptimePct, row.IncidentCount, row.DowntimeMinutes, row.MTTRMinutes))
		}
		writeMarkdown(w, origin+prefix+"/rankings/", b.String())
		return true

	case strings.HasPrefix(clean, "errors/"):
		slug := strings.TrimPrefix(clean, "errors/")
		var body string
		switch slug {
		case "claude-529-overloaded":
			body = "# Claude 529 Overloaded Error: Fix, 529 vs 429 & Live Status\n\nHTTP 529 (overloaded_error) means global Anthropic server saturation and does NOT count against personal quota. HTTP 429 (rate_limit_error) is a personal RPM/TPM or spend limit.\n\n- Check live status: " + origin + prefix + "/status/anthropic/\n- Curl probe: `curl -sS https://status.anthropic.com/api/v2/status.json`\n- Claude Code mitigation: `claude --fallback-model claude-sonnet-4-5`\n"
		case "openai-429-rate-limit":
			body = "# OpenAI API 429 & 500 Errors: Rate Limit vs Insufficient Quota vs Outage\n\n429 rate_limit_exceeded is temporary RPM/TPM throttling; 429 insufficient_quota means $0 prepaid API balance; 500/503 indicates an OpenAI server incident.\n\n- Check live status: " + origin + prefix + "/status/openai/\n"
		case "cloudflare-520-522-524":
			body = "# Cloudflare 520, 522 & 524 Errors: Origin vs Edge Curl Debug\n\n520 = invalid/empty origin response; 522 = origin TCP timeout (15s); 524 = origin HTTP response exceeded 100s.\n\n- Check live status: " + origin + prefix + "/status/cloudflare/\n"
		default:
			return false
		}
		writeMarkdown(w, origin+prefix+"/errors/"+slug+"/", body)
		return true

	case clean == "compare" || clean == "about" || clean == "mcp-guide":
		body := fmt.Sprintf("# StatusTape — %s\n\nSee %s%s/%s/ or %s/llms.txt for live API and MCP documentation.\n",
			strings.ToUpper(clean), origin, prefix, clean, origin)
		writeMarkdown(w, origin+prefix+"/"+clean+"/", body)
		return true
	}
	return false
}

func writeMarkdown(w http.ResponseWriter, canonical, body string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("Vary", "Accept")
	w.Header().Set("Link", fmt.Sprintf("<%s>; rel=\"canonical\"", canonical))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
