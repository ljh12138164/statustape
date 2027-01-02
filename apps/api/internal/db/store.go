package db

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"statustape/internal/config"
	"statustape/internal/model"
)

type IncidentFilter struct {
	Service       string
	Category      string
	Impact        string
	Days          int
	Limit         int
	IndexableOnly bool
}

type Diagnostics struct {
	GeneratedAt time.Time       `json:"generated_at"`
	Services    int             `json:"services"`
	RecentRuns  []model.PollRun `json:"recent_runs"`
}

type Store interface {
	Close()
	Ping(ctx context.Context) error
	SyncServices(ctx context.Context, services []config.ServiceConfig) error
	RecordPollSuccess(ctx context.Context, slug string, res *model.PollResult, durationMS int, observedAt time.Time) (newIndexableIDs []int64, err error)
	RecordPollFailure(ctx context.Context, slug string, httpStatus int, errMsg string, durationMS int, observedAt time.Time) error
	PruneOldPollRuns(ctx context.Context, retentionDays int) error

	GetLiveStatus(ctx context.Context) (*model.LiveStatusSnapshot, error)
	ListServices(ctx context.Context, category, status string) ([]model.ServiceSummary, error)
	GetServiceDetail(ctx context.Context, slug string, days, incidentLimit int) (*model.ServiceDetail, error)
	ListIncidents(ctx context.Context, f IncidentFilter) ([]model.Incident, error)
	GetIncidentByID(ctx context.Context, id int64) (*model.Incident, error)
	GetRankings(ctx context.Context, days int, category string) ([]model.RankingRow, error)
	GetDiagnostics(ctx context.Context, limit int) (*Diagnostics, error)
}

func isGenericComponentList(comps []string) bool {
	if len(comps) == 0 {
		return true
	}
	if len(comps) == 1 {
		switch strings.ToLower(strings.TrimSpace(comps[0])) {
		case "", "xai", "aws", "google cloud":
			return true
		}
	}
	return false
}

func incidentMinuteWeight(inc model.Incident, totalComponents int) float64 {
	var sev float64
	switch inc.Impact {
	case model.ImpactCritical:
		sev = 1.0
	case model.ImpactMajor:
		sev = 0.75
	case model.ImpactMinor:
		sev = 0.25
	default:
		return 0
	}

	var ratio float64
	if totalComponents <= 1 {
		ratio = 1.0
	} else if !isGenericComponentList(inc.AffectedComponents) {
		ratio = float64(len(inc.AffectedComponents)) / float64(totalComponents)
		if ratio < 0.02 {
			ratio = 0.02
		} else if ratio > 1.0 {
			ratio = 1.0
		}
	} else {
		switch inc.Impact {
		case model.ImpactCritical:
			ratio = 0.8
		case model.ImpactMajor:
			ratio = 0.4
		default:
			ratio = 0.15
		}
	}

	w := sev * ratio
	if w < 0.005 {
		w = 0.005
	} else if w > 1.0 {
		w = 1.0
	}
	return w
}

func computeDailyRollupsFromIncidents(incidents []model.Incident, totalComponents, days int, now time.Time) []model.DailyRollup {
	if days <= 0 {
		days = 90
	}
	nowUTC := now.UTC()
	todayUTC := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	startUTC := todayUTC.AddDate(0, 0, -(days - 1))

	byDay := make(map[string]*model.DailyRollup, days)
	for i := 0; i < days; i++ {
		d := startUTC.AddDate(0, 0, i).Format("2006-01-02")
		byDay[d] = &model.DailyRollup{
			DayUTC:      d,
			WorstImpact: model.ImpactNone,
			UptimePct:   100.0,
		}
	}

	dayLoss := make(map[string]*[1440]float64)
	startedImpact := make(map[string]string)
	peakImpact := make(map[string]string)

	for _, inc := range incidents {
		if inc.Impact == model.ImpactMaintenance || inc.Impact == model.ImpactNone {
			continue
		}
		w := incidentMinuteWeight(inc, totalComponents)
		if w <= 0 {
			continue
		}
		incStart := inc.StartedAt.UTC()
		if incStart.After(nowUTC) {
			continue
		}
		incEnd := nowUTC
		if inc.ResolvedAt != nil && !inc.ResolvedAt.IsZero() {
			incEnd = inc.ResolvedAt.UTC()
		} else if inc.DurationMinutes > 0 {
			incEnd = incStart.Add(time.Duration(inc.DurationMinutes) * time.Minute)
		}
		if incEnd.Before(incStart) {
			incEnd = incStart
		}
		if incEnd.After(nowUTC) {
			incEnd = nowUTC
		}
		if incEnd.Before(startUTC) {
			continue
		}

		startKey := incStart.Format("2006-01-02")
		if model.ImpactSeverity(inc.Impact) > model.ImpactSeverity(startedImpact[startKey]) {
			startedImpact[startKey] = inc.Impact
		}

		dayCursor := time.Date(incStart.Year(), incStart.Month(), incStart.Day(), 0, 0, 0, 0, time.UTC)
		if dayCursor.Before(startUTC) {
			dayCursor = startUTC
		}
		for !dayCursor.After(todayUTC) && !dayCursor.After(incEnd) {
			nextDay := dayCursor.AddDate(0, 0, 1)
			segStart := incStart
			if segStart.Before(dayCursor) {
				segStart = dayCursor
			}
			segEnd := incEnd
			if segEnd.After(nextDay) {
				segEnd = nextDay
			}

			startMin := int(segStart.Sub(dayCursor).Minutes())
			endMin := int(math.Ceil(segEnd.Sub(dayCursor).Minutes()))
			if startMin < 0 {
				startMin = 0
			}
			if endMin <= startMin {
				endMin = startMin + 1
			}
			if endMin > 1440 {
				endMin = 1440
			}

			key := dayCursor.Format("2006-01-02")
			if r, ok := byDay[key]; ok {
				r.IncidentCount++
				if model.ImpactSeverity(inc.Impact) > model.ImpactSeverity(peakImpact[key]) {
					peakImpact[key] = inc.Impact
				}
				arr := dayLoss[key]
				if arr == nil {
					arr = &[1440]float64{}
					dayLoss[key] = arr
				}
				for m := startMin; m < endMin; m++ {
					v := arr[m] + w
					if v > 1.0 {
						v = 1.0
					}
					arr[m] = v
				}
			}
			dayCursor = nextDay
		}
	}

	out := make([]model.DailyRollup, 0, days)
	for i := 0; i < days; i++ {
		d := startUTC.AddDate(0, 0, i).Format("2006-01-02")
		r := byDay[d]
		var effectiveDown float64
		var degMins int
		if arr := dayLoss[d]; arr != nil {
			for m := 0; m < 1440; m++ {
				if arr[m] > 0 {
					effectiveDown += arr[m]
					if arr[m] < 0.5 {
						degMins++
					}
				}
			}
		}
		if effectiveDown > 1440 {
			effectiveDown = 1440
		}
		r.DowntimeMinutes = int(math.Round(effectiveDown))
		r.DegradedMinutes = degMins
		pct := (1440.0 - effectiveDown) / 1440.0 * 100.0
		r.UptimePct = math.Round(pct*1000) / 1000

		switch {
		case effectiveDown >= 60.0:
			if peakImpact[d] != "" {
				r.WorstImpact = peakImpact[d]
			} else {
				r.WorstImpact = model.ImpactMajor
			}
		case effectiveDown >= 15.0:
			if peakImpact[d] == model.ImpactCritical || peakImpact[d] == model.ImpactMajor {
				r.WorstImpact = model.ImpactMajor
			} else {
				r.WorstImpact = model.ImpactMinor
			}
		case startedImpact[d] != "":
			r.WorstImpact = startedImpact[d]
		default:
			r.WorstImpact = model.ImpactNone
		}
		out = append(out, *r)
	}
	return out
}

func computeWindowStats(incidents []model.Incident, totalComponents, days int, now time.Time) (uptimePct float64, incCount, downMins, mttrMins int) {
	rollups := computeDailyRollupsFromIncidents(incidents, totalComponents, days, now)
	var sumPct float64
	for _, r := range rollups {
		sumPct += r.UptimePct
		downMins += r.DowntimeMinutes
	}
	if len(rollups) > 0 {
		uptimePct = math.Round((sumPct/float64(len(rollups)))*1000) / 1000
	} else {
		uptimePct = 100.0
	}

	cutoff := now.UTC().AddDate(0, 0, -days)
	var resolvedDurs []int
	for _, inc := range incidents {
		if inc.StartedAt.UTC().Before(cutoff) || inc.StartedAt.UTC().After(now.UTC()) {
			continue
		}
		if inc.Impact == model.ImpactMaintenance || inc.Impact == model.ImpactNone {
			continue
		}
		incCount++
		if inc.ResolvedAt != nil && inc.DurationMinutes > 0 {
			resolvedDurs = append(resolvedDurs, inc.DurationMinutes)
		}
	}
	if len(resolvedDurs) > 0 {
		sort.Ints(resolvedDurs)
		mid := len(resolvedDurs) / 2
		if len(resolvedDurs)%2 == 0 {
			mttrMins = (resolvedDurs[mid-1] + resolvedDurs[mid]) / 2
		} else {
			mttrMins = resolvedDurs[mid]
		}
	}
	return uptimePct, incCount, downMins, mttrMins
}

// computeSummaryWindows calculates 90d rollups once and derives both 30d and 90d
// summary stats plus the trailing 30-day heatmap slice without redundant scans.
func computeSummaryWindows(incidents []model.Incident, totalComponents int, now time.Time) (u30 float64, c30 int, u90 float64, c90 int, mttr90 int, recent30 []model.DailyRollup) {
	rollups90 := computeDailyRollupsFromIncidents(incidents, totalComponents, 90, now)
	var sum90, sum30 float64
	start30 := len(rollups90) - 30
	if start30 < 0 {
		start30 = 0
	}
	for i, r := range rollups90 {
		sum90 += r.UptimePct
		if i >= start30 {
			sum30 += r.UptimePct
		}
	}
	if len(rollups90) > 0 {
		u90 = math.Round((sum90/float64(len(rollups90)))*1000) / 1000
	} else {
		u90 = 100.0
	}
	recent30 = make([]model.DailyRollup, len(rollups90)-start30)
	copy(recent30, rollups90[start30:])
	if len(recent30) > 0 {
		u30 = math.Round((sum30/float64(len(recent30)))*1000) / 1000
	} else {
		u30 = 100.0
	}

	nowUTC := now.UTC()
	cut30 := nowUTC.AddDate(0, 0, -30)
	cut90 := nowUTC.AddDate(0, 0, -90)
	var resolved90 []int
	for _, inc := range incidents {
		t := inc.StartedAt.UTC()
		if t.Before(cut90) || t.After(nowUTC) {
			continue
		}
		if inc.Impact == model.ImpactMaintenance || inc.Impact == model.ImpactNone {
			continue
		}
		c90++
		if !t.Before(cut30) {
			c30++
		}
		if inc.ResolvedAt != nil && inc.DurationMinutes > 0 {
			resolved90 = append(resolved90, inc.DurationMinutes)
		}
	}
	if len(resolved90) > 0 {
		sort.Ints(resolved90)
		mid := len(resolved90) / 2
		if len(resolved90)%2 == 0 {
			mttr90 = (resolved90[mid-1] + resolved90[mid]) / 2
		} else {
			mttr90 = resolved90[mid]
		}
	}
	return u30, c30, u90, c90, mttr90, recent30
}
