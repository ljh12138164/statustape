import { useEffect, useMemo, useState } from "react";
import { ArrowLeftRight, ArrowRight, CheckCircle2, Search } from "lucide-react";
import { DICT, type IncidentLifecycle, type ServiceCategory } from "@/i18n/dict";
import { feedHref, localizePath, type SupportedLocale } from "@/i18n/locales";
import {
  fetchLiveStatus,
  formatDuration,
  type IncidentDTO,
  type LiveStatusSnapshotDTO,
  type ServiceSummaryDTO,
} from "@/lib/api";
import { ImpactBadge, StatusBadge } from "./StatusBadge";
import { UptimeHeatmap } from "./UptimeHeatmap";

interface Props {
  locale: SupportedLocale;
  initialServices: ServiceSummaryDTO[];
  initialIncidents: IncidentDTO[];
}

export function LiveOverviewWorkspace({ locale, initialServices, initialIncidents }: Props) {
  const t = DICT[locale];
  const [services, setServices] = useState<ServiceSummaryDTO[]>(initialServices);
  const [snapshot, setSnapshot] = useState<LiveStatusSnapshotDTO | null>(null);
  const [onlyIssues, setOnlyIssues] = useState(false);
  const [query, setQuery] = useState("");

  useEffect(() => {
    let active = true;
    fetchLiveStatus().then((snap) => {
      if (!active || !snap) return;
      setSnapshot(snap);
      const map = new Map(snap.services.map((s) => [s.slug, s]));
      setServices((prev) =>
        prev.map((svc) => {
          const live = map.get(svc.slug);
          if (!live) return svc;
          return {
            ...svc,
            overall_status: live.overall_status,
            active_incident_count: live.active_incident_count,
            last_checked_at: live.last_checked_at || svc.last_checked_at,
            probe_jitter: live.probe_jitter,
          };
        }),
      );
    });
    return () => {
      active = false;
    };
  }, []);

  const summary = useMemo(() => {
    const validUptime = services.filter((s) => typeof s.uptime_90d === "number" && s.uptime_90d > 0);
    const avgUptime =
      validUptime.length > 0
        ? validUptime.reduce((acc, s) => acc + s.uptime_90d, 0) / validUptime.length
        : 100;
    const withMttr = services.filter((s) => (s.mttr_minutes_90d || 0) > 0);
    const avgMttr =
      withMttr.length > 0
        ? Math.round(withMttr.reduce((acc, s) => acc + s.mttr_minutes_90d, 0) / withMttr.length)
        : 0;
    const totalInc90 = services.reduce((acc, s) => acc + (s.incidents_90d || 0), 0);
    return { avgUptime, avgMttr, totalInc90 };
  }, [services]);

  const byCategory = useMemo(() => {
    const q = query.trim().toLowerCase();
    const groups: Record<ServiceCategory, ServiceSummaryDTO[]> = {
      ai: [],
      dev: [],
      cloud: [],
      collab: [],
    };
    for (const s of services) {
      if (onlyIssues && s.overall_status === "operational") continue;
      if (q && !s.name.toLowerCase().includes(q) && !s.slug.toLowerCase().includes(q)) continue;
      if (s.category in groups) groups[s.category].push(s);
    }
    (Object.keys(groups) as ServiceCategory[]).forEach((k) => {
      groups[k].sort((a, b) => {
        const aDeg = a.overall_status !== "operational" && a.overall_status !== "unknown" ? 0 : 1;
        const bDeg = b.overall_status !== "operational" && b.overall_status !== "unknown" ? 0 : 1;
        return aDeg - bDeg;
      });
    });
    return groups;
  }, [services, onlyIssues, query]);

  const activeAlerts =
    snapshot?.active_incidents ??
    initialIncidents.filter((i) => i.status !== "resolved" && i.status !== "postmortem");

  const renderServiceRow = (svc: ServiceSummaryDTO) => (
    <a
      key={svc.slug}
      href={localizePath(`/status/${svc.slug}/`, locale)}
      className="st-svc-row"
    >
      <span className="st-svc-name">
        <span>{svc.name}</span>
        {svc.probe_jitter && (
          <span
            title={locale === "zh" ? "边缘探测出现波动（非官方确认故障）" : "Edge probe jitter (unconfirmed by official status)"}
            style={{
              marginLeft: 6,
              padding: "1px 5px",
              borderRadius: 4,
              fontSize: 10.5,
              fontWeight: 600,
              background: "rgba(217, 119, 6, 0.14)",
              color: "#d97706",
            }}
          >
            {locale === "zh" ? "探测波动" : "Jitter"}
          </span>
        )}
      </span>
      <UptimeHeatmap days={svc.recent_days_30 || []} mini />
      <span className="st-svc-pct">{svc.uptime_90d.toFixed(2)}%</span>
      <StatusBadge status={svc.overall_status} locale={locale} />
    </a>
  );

  const renderCategoryPanel = (cat: ServiceCategory, twoCol = false) => {
    const list = byCategory[cat];
    return (
      <section className="st-panel" key={cat}>
        <div className="st-panel-head">
          <div className="st-panel-title-wrap">
            <span>{t.categories[cat]}</span>
            <span className="st-count-chip">{list.length}</span>
          </div>
          {twoCol ? (
            <div className="st-panel-meta">
              <span className="st-legend-item">
                <span className="st-legend-swatch" style={{ background: "var(--st-op-bar)" }} />
                {t.statuses.operational}
              </span>
              <span className="st-legend-item">
                <span className="st-legend-swatch" style={{ background: "var(--st-deg-bar)" }} />
                {t.statuses.degraded}
              </span>
              <span className="st-legend-item">
                <span className="st-legend-swatch" style={{ background: "var(--st-maj-bar)" }} />
                {t.statuses.major_outage}
              </span>
            </div>
          ) : (
            <span className="st-panel-meta">24d · 90d SLA</span>
          )}
        </div>
        {list.length === 0 ? (
          <div style={{ padding: "10px 4px", fontSize: 12.5, color: "var(--text-dim)" }}>—</div>
        ) : (
          <div className={twoCol ? "st-infra-2col" : "st-svc-list"}>
            {list.map(renderServiceRow)}
          </div>
        )}
      </section>
    );
  };

  return (
    <div>
      {/* Scheme A: Unified Positioning + Active Official Incidents + Search/Anomaly Bar */}
      <section className="st-bar-banner">
        <div className="st-bar-left">
          <div className="st-bar-title-block">
            <h1 className="st-bar-h1">{t.home.h1}</h1>
            <p className="st-bar-sub">{t.home.sub}</p>
          </div>
          <div className="st-bar-alerts">
            {activeAlerts.length > 0 ? (
              activeAlerts.slice(0, 2).map((inc) => (
                <a
                  key={inc.id}
                  href={localizePath(
                    inc.is_indexable
                      ? `/incident/${inc.service_slug}/${inc.id}/`
                      : `/status/${inc.service_slug}/`,
                    locale,
                  )}
                  className="st-alert-chip"
                >
                  <span className="st-dot" data-status="degraded" />
                  <strong>{inc.service_name || inc.service_slug}</strong>
                  <span className="st-alert-chip-title">{inc.title}</span>
                  <span className="st-alert-chip-tag">
                    {t.lifecycle[inc.status as IncidentLifecycle] || inc.status}
                  </span>
                </a>
              ))
            ) : (
              <span className="st-ok-pill">
                <CheckCircle2 size={14} />
                <span>{t.home.allOperational}</span>
              </span>
            )}
          </div>
        </div>

        <div className="st-bar-right">
          <div className="st-search-wrap" style={{ position: "relative", display: "inline-flex", alignItems: "center" }}>
            <Search
              size={14}
              style={{ position: "absolute", left: 9, color: "var(--text-dim)", pointerEvents: "none" }}
            />
            <input
              type="search"
              className="st-input"
              style={{ paddingLeft: 28 }}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t.home.searchPlaceholder}
              aria-label={t.home.searchPlaceholder}
            />
          </div>
          <button
            type="button"
            className="st-pill"
            data-active={onlyIssues ? "true" : undefined}
            aria-pressed={onlyIssues}
            onClick={() => setOnlyIssues((v) => !v)}
          >
            <span className="st-dot" data-status="degraded" />
            <span>{t.home.onlyIssues}</span>
          </button>
        </div>
      </section>

      {/* Scheme A: 12-Column Modular Grid (8 Left / 4 Right) */}
      <div className="st-modular-grid">
        <div className="st-mod-left">
          <div className="st-cat-top-row">
            {renderCategoryPanel("ai")}
            <div className="st-cat-stack">
              {renderCategoryPanel("cloud")}
              {renderCategoryPanel("collab")}
            </div>
          </div>
          {renderCategoryPanel("dev", true)}
        </div>

        <aside className="st-mod-right">
          {/* 90-Day SLA & MTTR Summary + Quick Compare */}
          <section className="st-panel">
            <div className="st-panel-head">
              <span className="st-panel-title-wrap">{t.home.slaSummaryTitle}</span>
              <span className="st-panel-meta">90d</span>
            </div>
            <div className="st-summary-grid">
              <div className="st-summary-tile">
                <div className="st-summary-lbl">{t.home.avgUptime90d}</div>
                <div className="st-summary-val">{summary.avgUptime.toFixed(2)}%</div>
              </div>
              <div className="st-summary-tile">
                <div className="st-summary-lbl">{t.home.avgMttr90d}</div>
                <div className="st-summary-val">
                  {summary.avgMttr > 0 ? formatDuration(summary.avgMttr) : "—"}
                </div>
              </div>
              <div className="st-summary-tile">
                <div className="st-summary-lbl">{t.home.archived90d}</div>
                <div className="st-summary-val">{summary.totalInc90}</div>
              </div>
            </div>
            <a
              href={`${localizePath("/compare/", locale)}?services=openai,anthropic,gcp-gemini`}
              className="st-compare-banner"
            >
              <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
                <ArrowLeftRight size={14} />
                <span>{t.home.quickCompareLabel}</span>
              </span>
              <ArrowRight size={14} />
            </a>
          </section>

          {/* Recent Archived Incidents & Official RSS Stream */}
          <section className="st-panel">
            <div className="st-panel-head">
              <span className="st-panel-title-wrap">{t.home.recentIncidents}</span>
              <span className="st-panel-meta">{Math.min(initialIncidents.length, 6)}</span>
            </div>
            <div className="st-incident-stream">
              {initialIncidents.length === 0 ? (
                <p style={{ margin: 0, color: "var(--text-muted)", fontSize: 12.5 }}>{t.home.noIncidents}</p>
              ) : (
                initialIncidents.slice(0, 6).map((inc) => (
                  <article key={inc.id} className="st-incident-item">
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        gap: 8,
                        marginBottom: 3,
                      }}
                    >
                      <div style={{ display: "inline-flex", alignItems: "center", gap: 6, minWidth: 0 }}>
                        <a
                          href={localizePath(`/status/${inc.service_slug}/`, locale)}
                          style={{ fontWeight: 650, fontSize: 12.5 }}
                        >
                          {inc.service_name || inc.service_slug}
                        </a>
                        <ImpactBadge impact={inc.impact} locale={locale} />
                      </div>
                      <span className="mono" style={{ fontSize: 11, color: "var(--text-dim)", flexShrink: 0 }}>
                        {inc.status === "resolved" || inc.status === "postmortem"
                          ? formatDuration(inc.duration_minutes)
                          : t.incident.ongoing}
                      </span>
                    </div>
                    <a
                      href={localizePath(
                        inc.is_indexable
                          ? `/incident/${inc.service_slug}/${inc.id}/`
                          : `/incident/?id=${inc.id}`,
                        locale,
                      )}
                      style={{
                        display: "block",
                        fontSize: 12,
                        color: "var(--text-muted)",
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                      }}
                    >
                      {inc.title}
                    </a>
                  </article>
                ))
              )}
            </div>
          </section>

          {/* Machine-Readable Feeds & Read-Only MCP */}
          <section className="st-panel">
            <div className="st-panel-head">
              <span className="st-panel-title-wrap">{t.home.feedsAndMcpTitle}</span>
              <span className="st-panel-meta">{t.home.publicNoAuth}</span>
            </div>
            <div className="st-feeds-grid">
              <a className="st-endpoint-btn" href={feedHref("rss", locale)} data-umami-event="copy_feed">
                /rss.xml
              </a>
              <a className="st-endpoint-btn" href={feedHref("atom", locale)} data-umami-event="copy_feed">
                /atom.xml
              </a>
              <a className="st-endpoint-btn is-primary" href={localizePath("/mcp-guide/", locale)}>
                POST /mcp
              </a>
            </div>
          </section>
        </aside>
      </div>
    </div>
  );
}
