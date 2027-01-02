package api

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"

	"statustape/internal/model"
)

var badgeSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func (s *Server) handleBadgeSVG(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.PathValue("slug"))
	if !strings.HasSuffix(raw, ".svg") {
		http.NotFound(w, r)
		return
	}
	slug := strings.TrimSuffix(raw, ".svg")
	if !badgeSlugRe.MatchString(slug) {
		http.NotFound(w, r)
		return
	}

	metric := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("metric")))
	if metric == "" {
		metric = "status"
	}
	style := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("style")))
	customLabel := strings.TrimSpace(r.URL.Query().Get("label"))
	if runes := []rune(customLabel); len(runes) > 32 {
		customLabel = string(runes[:32])
	}

	svcs, err := s.getServicesCached(r.Context())
	if err != nil {
		writeSVG(w, http.StatusServiceUnavailable, renderBadgeSVG("status", "unavailable", "#64748b", style))
		return
	}

	var found *model.ServiceSummary
	for i := range svcs {
		if svcs[i].Slug == slug {
			found = &svcs[i]
			break
		}
	}
	if found == nil {
		writeSVG(w, http.StatusNotFound, renderBadgeSVG("statustape", "not found", "#64748b", style))
		return
	}

	label := found.Name
	if customLabel != "" {
		label = customLabel
	}
	var value, color string
	switch metric {
	case "uptime30d":
		value = fmt.Sprintf("%.2f%% (30d)", found.Uptime30d)
		color = uptimeBadgeColor(found.Uptime30d)
	case "uptime90d":
		value = fmt.Sprintf("%.2f%% (90d)", found.Uptime90d)
		color = uptimeBadgeColor(found.Uptime90d)
	default:
		value, color = statusBadgeMeta(found.OverallStatus)
	}
	writeSVG(w, http.StatusOK, renderBadgeSVG(label, value, color, style))
}

func writeSVG(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}

func statusBadgeMeta(status string) (string, string) {
	switch status {
	case model.StatusOperational:
		return "operational", "#16a34a"
	case model.StatusDegraded:
		return "degraded", "#d97706"
	case model.StatusPartialOutage:
		return "partial outage", "#ea580c"
	case model.StatusMajorOutage:
		return "major outage", "#dc2626"
	case model.StatusMaintenance:
		return "maintenance", "#2563eb"
	default:
		return "unknown", "#64748b"
	}
}

func uptimeBadgeColor(pct float64) string {
	switch {
	case pct >= 99.9:
		return "#16a34a"
	case pct >= 99.0:
		return "#d97706"
	default:
		return "#dc2626"
	}
}

func estimateBadgeTextWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 0x7f {
			w += 11
		} else if strings.ContainsRune("ilIjtfr1.,:;!| ", r) {
			w += 5
		} else if strings.ContainsRune("mwMW@", r) {
			w += 9
		} else {
			w += 7
		}
	}
	if w < 24 {
		w = 24
	}
	return w + 14
}

func renderBadgeSVG(label, value, color, style string) string {
	lw := estimateBadgeTextWidth(label)
	rw := estimateBadgeTextWidth(value)
	total := lw + rw
	rx := "3"
	if style == "flat-square" {
		rx = "0"
	}
	escLabel := html.EscapeString(label)
	escValue := html.EscapeString(value)
	aria := html.EscapeString(label + ": " + value)
	lx := lw * 5
	rxPos := lw*10 + rw*5

	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s">`+
			`<title>%s</title>`+
			`<clipPath id="r"><rect width="%d" height="20" rx="%s" fill="#fff"/></clipPath>`+
			`<g clip-path="url(#r)">`+
			`<rect width="%d" height="20" fill="#334155"/>`+
			`<rect x="%d" width="%d" height="20" fill="%s"/>`+
			`</g>`+
			`<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" text-rendering="geometricPrecision" font-size="110">`+
			`<text x="%d" y="140" transform="scale(.1)" fill="#fff">%s</text>`+
			`<text x="%d" y="140" transform="scale(.1)" fill="#fff" font-weight="600">%s</text>`+
			`</g></svg>`,
		total, aria, aria, total, rx, lw, lw, rw, color, lx, escLabel, rxPos, escValue,
	)
}
