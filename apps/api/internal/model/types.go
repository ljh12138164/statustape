package model

import (
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	StatusOperational   = "operational"
	StatusDegraded      = "degraded"
	StatusPartialOutage = "partial_outage"
	StatusMajorOutage   = "major_outage"
	StatusMaintenance   = "maintenance"
	StatusUnknown       = "unknown"
)

const (
	ImpactNone        = "none"
	ImpactMinor       = "minor"
	ImpactMajor       = "major"
	ImpactCritical    = "critical"
	ImpactMaintenance = "maintenance"
)

func StatusSeverity(s string) int {
	switch s {
	case StatusMajorOutage:
		return 5
	case StatusPartialOutage:
		return 4
	case StatusDegraded:
		return 3
	case StatusMaintenance:
		return 2
	case StatusUnknown:
		return 1
	default:
		return 0
	}
}

func ImpactSeverity(imp string) int {
	switch imp {
	case ImpactCritical:
		return 4
	case ImpactMajor:
		return 3
	case ImpactMinor:
		return 2
	case ImpactMaintenance:
		return 1
	default:
		return 0
	}
}

// ComputeIndexable enforces the thin-content SEO guard:
// only non-maintenance incidents lasting >= 5 minutes or with impact >= minor are indexable.
func ComputeIndexable(impact string, durationMinutes int) bool {
	imp := strings.ToLower(strings.TrimSpace(impact))
	if imp == ImpactMaintenance {
		return false
	}
	switch imp {
	case ImpactMinor, ImpactMajor, ImpactCritical:
		return true
	}
	return durationMinutes >= 5
}

func NormalizeImpact(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "high", "service_outage", "major_outage":
		return ImpactCritical
	case "major", "medium", "service_disruption", "partial_outage":
		return ImpactMajor
	case "minor", "low", "degraded", "service_information":
		return ImpactMinor
	case "maintenance", "scheduled":
		return ImpactMaintenance
	default:
		return ImpactNone
	}
}

func NormalizeIncidentStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "resolved", "completed", "available":
		return "resolved"
	case "postmortem":
		return "postmortem"
	case "scheduled":
		return "scheduled"
	case "in_progress", "in progress":
		return "in_progress"
	case "monitoring", "verifying":
		return "monitoring"
	case "identified":
		return "identified"
	default:
		return "investigating"
	}
}

// IsActiveOutage reports whether an incident represents a live, non-maintenance disruption.
func IsActiveOutage(inc Incident) bool {
	if inc.Impact == ImpactMaintenance {
		return false
	}
	switch inc.Status {
	case "resolved", "postmortem", "scheduled", "completed":
		return false
	}
	return true
}

func NormalizeComponentStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "operational", "available", "up", "none":
		return StatusOperational
	case "degraded_performance", "degraded", "minor", "service_information":
		return StatusDegraded
	case "partial_outage", "major", "service_disruption":
		return StatusPartialOutage
	case "major_outage", "critical", "outage", "down", "service_outage":
		return StatusMajorOutage
	case "under_maintenance", "maintenance":
		return StatusMaintenance
	default:
		return StatusUnknown
	}
}

var (
	scriptStyleRe = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	breakTagRe    = regexp.MustCompile(`(?i)(?:<br\s*/?>|</(?:p|div|li|tr|h[1-6]|blockquote)\s*>)`)
	anyTagRe      = regexp.MustCompile(`<[^>]+>`)
	multiSpaceRe  = regexp.MustCompile(`[ \t\f\v]+`)
)

// SanitizeText strips HTML/scripts into XSS-safe plain text capped at maxRunes.
func SanitizeText(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = scriptStyleRe.ReplaceAllString(s, " ")
	s = breakTagRe.ReplaceAllString(s, "\n")
	s = anyTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)

	rawLines := strings.Split(s, "\n")
	lines := make([]string, 0, len(rawLines))
	blankPrev := false
	for _, line := range rawLines {
		cleaned := strings.TrimSpace(multiSpaceRe.ReplaceAllString(line, " "))
		if cleaned == "" {
			if len(lines) > 0 && !blankPrev {
				lines = append(lines, "")
				blankPrev = true
			}
			continue
		}
		lines = append(lines, cleaned)
		blankPrev = false
	}
	out := strings.TrimSpace(strings.Join(lines, "\n"))
	if maxRunes > 0 {
		runes := []rune(out)
		if len(runes) > maxRunes {
			out = strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
		}
	}
	return out
}

type Component struct {
	ServiceSlug  string    `json:"service_slug,omitempty"`
	ComponentKey string    `json:"component_key"`
	Name         string    `json:"name"`
	GroupName    string    `json:"group_name,omitempty"`
	Status       string    `json:"status"`
	Position     int       `json:"position"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type IncidentUpdate struct {
	ID               int64     `json:"id,omitempty"`
	IncidentID       int64     `json:"incident_id,omitempty"`
	ExternalUpdateID string    `json:"external_update_id"`
	Status           string    `json:"status"`
	Body             string    `json:"body"`
	CreatedAt        time.Time `json:"created_at"`
}

type Incident struct {
	ID                 int64            `json:"id"`
	ServiceSlug        string           `json:"service_slug"`
	ServiceName        string           `json:"service_name,omitempty"`
	Category           string           `json:"category,omitempty"`
	ExternalID         string           `json:"external_id"`
	Title              string           `json:"title"`
	Impact             string           `json:"impact"`
	Status             string           `json:"status"`
	StartedAt          time.Time        `json:"started_at"`
	ResolvedAt         *time.Time       `json:"resolved_at,omitempty"`
	DurationMinutes    int              `json:"duration_minutes"`
	AffectedComponents []string         `json:"affected_components"`
	OfficialURL        string           `json:"official_url"`
	Summary            string           `json:"summary"`
	IsIndexable        bool             `json:"is_indexable"`
	FirstSeenAt        time.Time        `json:"first_seen_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
	Updates            []IncidentUpdate `json:"updates,omitempty"`
}

type DailyRollup struct {
	DayUTC          string  `json:"day_utc"`
	DowntimeMinutes int     `json:"downtime_minutes"`
	DegradedMinutes int     `json:"degraded_minutes"`
	IncidentCount   int     `json:"incident_count"`
	WorstImpact     string  `json:"worst_impact"`
	UptimePct       float64 `json:"uptime_pct"`
}

type ServiceSummary struct {
	Slug                string        `json:"slug"`
	Name                string        `json:"name"`
	Category            string        `json:"category"`
	OfficialURL         string        `json:"official_url"`
	OverallStatus       string        `json:"overall_status"`
	StatusDescription   string        `json:"status_description"`
	ActiveIncidentCount int           `json:"active_incident_count"`
	LastCheckedAt       *time.Time    `json:"last_checked_at,omitempty"`
	LastOKAt            *time.Time    `json:"last_ok_at,omitempty"`
	LastChangedAt       *time.Time    `json:"last_changed_at,omitempty"`
	LastRelayFallbackAt *time.Time    `json:"last_relay_fallback_at,omitempty"`
	ConsecutiveFailures int           `json:"consecutive_failures,omitempty"`
	ProbeJitter         bool          `json:"probe_jitter,omitempty"`
	Uptime30d           float64       `json:"uptime_30d"`
	Uptime90d           float64       `json:"uptime_90d"`
	Incidents30d        int           `json:"incidents_30d"`
	Incidents90d        int           `json:"incidents_90d"`
	MTTRMinutes90d      int           `json:"mttr_minutes_90d"`
	RecentDays30        []DailyRollup `json:"recent_days_30,omitempty"`
}

type ServiceDetail struct {
	Service    ServiceSummary `json:"service"`
	Components []Component    `json:"components"`
	Daily90d   []DailyRollup  `json:"daily_90d"`
	Incidents  []Incident     `json:"incidents"`
}

type LiveServiceItem struct {
	Slug                string     `json:"slug"`
	OverallStatus       string     `json:"overall_status"`
	ActiveIncidentCount int        `json:"active_incident_count"`
	LastCheckedAt       *time.Time `json:"last_checked_at,omitempty"`
	ProbeJitter         bool       `json:"probe_jitter,omitempty"`
}

type LiveIncidentBrief struct {
	ID          int64     `json:"id"`
	ServiceSlug string    `json:"service_slug"`
	ServiceName string    `json:"service_name"`
	Title       string    `json:"title"`
	Impact      string    `json:"impact"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"started_at"`
	IsIndexable bool      `json:"is_indexable"`
}

type LiveStatusSnapshot struct {
	GeneratedAt     time.Time           `json:"generated_at"`
	TotalServices   int                 `json:"total_services"`
	Operational     int                 `json:"operational"`
	DegradedOrDown  int                 `json:"degraded_or_down"`
	Unknown         int                 `json:"unknown"`
	Services        []LiveServiceItem   `json:"services"`
	ActiveIncidents []LiveIncidentBrief `json:"active_incidents"`
}

type RankingRow struct {
	ServiceSlug     string  `json:"service_slug"`
	ServiceName     string  `json:"service_name"`
	Category        string  `json:"category"`
	OverallStatus   string  `json:"overall_status"`
	UptimePct       float64 `json:"uptime_pct"`
	IncidentCount   int     `json:"incident_count"`
	DowntimeMinutes int     `json:"downtime_minutes"`
	MTTRMinutes     int     `json:"mttr_minutes"`
}

type PollRun struct {
	ID           int64     `json:"id"`
	ServiceSlug  string    `json:"service_slug"`
	StartedAt    time.Time `json:"started_at"`
	DurationMS   int       `json:"duration_ms"`
	HTTPStatus   int       `json:"http_status"`
	Status       string    `json:"status"`
	UsedFallback bool      `json:"used_fallback,omitempty"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

type PollResult struct {
	OverallStatus     string
	StatusDescription string
	HTTPStatus        int
	UsedRelayFallback bool
	Components        []Component
	Incidents         []Incident
}

// ComputeProbeJitter reports transient edge-probe issues (retry/relay fallback)
// while the official status still reports operational, never claiming an official outage.
func ComputeProbeJitter(overallStatus string, consecutiveFailures int, lastRelayFallbackAt *time.Time, now time.Time) bool {
	if overallStatus != StatusOperational {
		return false
	}
	if consecutiveFailures >= 1 {
		return true
	}
	if lastRelayFallbackAt != nil && now.Sub(*lastRelayFallbackAt) <= 15*time.Minute {
		return true
	}
	return false
}
