import { useEffect, useState } from "react";
import { Check, Copy, ExternalLink, Rss } from "lucide-react";
import { DICT } from "@/i18n/dict";
import { feedHref, localizePath, type SupportedLocale } from "@/i18n/locales";
import {
  formatDuration,
  type ServiceDetailDTO,
} from "@/lib/api";
import { getOfficialFeedUrl, type ServiceMeta } from "@/lib/serviceMeta";
import { ImpactBadge, StatusBadge } from "./StatusBadge";
import { UptimeHeatmap } from "./UptimeHeatmap";

interface Props {
  locale: SupportedLocale;
  meta: ServiceMeta;
  initialDetail: ServiceDetailDTO;
}

export function ServiceDetailWorkspace({ locale, meta, initialDetail }: Props) {
  const t = DICT[locale];
  const [detail, setDetail] = useState<ServiceDetailDTO>(initialDetail);
  const [showAllComponents, setShowAllComponents] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let active = true;
    fetch(`/api/v1/services/${meta.slug}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((fresh: ServiceDetailDTO | null) => {
        if (active && fresh && fresh.service) setDetail(fresh);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [meta.slug]);

  const components = detail.components || [];
  const daily90 = detail.daily_90d || [];
  const incidents = detail.incidents || [];
  const nonOpComponents = components.filter((c) => c.status !== "operational");
  const defaultLimit = 12;
  const canCollapse = nonOpComponents.length > 0 ? components.length > nonOpComponents.length : components.length > defaultLimit;
  const visibleComponents = showAllComponents
    ? components
    : nonOpComponents.length > 0
      ? nonOpComponents
      : components.slice(0, defaultLimit);

  const copyCmd = async () => {
    try {
      await navigator.clipboard.writeText(meta.checkCmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore
    }
  };

  const isAI = meta.category === "ai";

  return (
    <div>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 10, marginBottom: 14 }}>
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <StatusBadge status={detail.service.overall_status} locale={locale} />
          <span style={{ fontSize: 13, color: "var(--text-muted)" }}>{detail.service.status_description}</span>
        </div>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 8 }}>
          <a
            className="st-btn"
            href={feedHref("rss", locale, `service=${meta.slug}`)}
            data-umami-event="copy_feed"
          >
            <Rss size={13} />
            <span>RSS</span>
          </a>
          <a
            className="st-btn"
            href={getOfficialFeedUrl(meta.slug)}
            target="_blank"
            rel="noopener noreferrer"
          >
            <Rss size={13} />
            <span>RSS ({t.detail.officialPage})</span>
            <ExternalLink size={12} />
          </a>
          <a
            className="st-btn"
            href={meta.officialUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            <span>{t.detail.officialPage}</span>
            <ExternalLink size={13} />
          </a>
        </div>
      </div>

      <div className="st-kpi-grid">
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.uptime30d}</div>
          <div className="st-kpi-val">{detail.service.uptime_30d.toFixed(2)}%</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.uptime90d}</div>
          <div className="st-kpi-val">{detail.service.uptime_90d.toFixed(2)}%</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.incidents90d}</div>
          <div className="st-kpi-val">{detail.service.incidents_90d}</div>
        </div>
        <div className="st-kpi">
          <div className="st-kpi-label">{t.detail.mttr90d}</div>
          <div className="st-kpi-val">
            {detail.service.mttr_minutes_90d > 0 ? formatDuration(detail.service.mttr_minutes_90d) : "—"}
          </div>
        </div>
      </div>

      <section className="st-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 8, marginBottom: 10 }}>
          <h2 className="st-section-title" style={{ margin: 0 }}>{t.detail.heatmapTitle}</h2>
          <span style={{ fontSize: 12, color: "var(--text-dim)" }}>{t.detail.heatmapSub}</span>
        </div>
        <UptimeHeatmap days={daily90} />
      </section>

      <section className="st-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8, marginBottom: 10 }}>
          <h2 className="st-section-title" style={{ margin: 0 }}>
            {t.detail.componentsTitle} ({components.length})
          </h2>
          {canCollapse && (
            <button
              type="button"
              className="st-btn"
              onClick={() => setShowAllComponents((v) => !v)}
            >
              {showAllComponents ? t.detail.hideOperationalComponents : `${t.detail.showAllComponents} (${components.length})`}
            </button>
          )}
        </div>
        {visibleComponents.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: "var(--text-muted)" }}>{t.detail.noComponents}</p>
        ) : (
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(240px, 1fr))", gap: 8 }}>
            {visibleComponents.map((c) => (
              <div
                key={c.component_key}
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 8,
                  padding: "8px 10px",
                  border: "1px solid var(--border)",
                  borderRadius: "var(--radius-sm)",
                  fontSize: 12.5,
                }}
              >
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{c.name}</span>
                <StatusBadge status={c.status} locale={locale} />
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.incidentsTitle}</h2>
        {incidents.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: "var(--text-muted)" }}>{t.detail.noArchivedIncidents}</p>
        ) : (
          incidents.map((inc) => (
            <div key={inc.id} className="st-incident-item">
              <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                <a
                  href={localizePath(inc.is_indexable ? `/incident/${meta.slug}/${inc.id}/` : `/incident/?id=${inc.id}`, locale)}
                  style={{ fontWeight: 600 }}
                >
                  {inc.title}
                </a>
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <ImpactBadge impact={inc.impact} locale={locale} />
                  <span className="mono" style={{ fontSize: 12, color: "var(--text-dim)" }}>
                    {inc.started_at.slice(0, 10)} · {formatDuration(inc.duration_minutes)}
                  </span>
                </div>
              </div>
              {inc.summary && (
                <p style={{ margin: "4px 0 0", fontSize: 12.5, color: "var(--text-muted)" }}>{inc.summary}</p>
              )}
            </div>
          ))
        )}
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.troubleshootTitle}</h2>
        <p style={{ margin: "0 0 8px", fontSize: 12.5, color: "var(--text-muted)" }}>
          {t.detail.quickCheckCmd} · <code>{meta.errorCodes}</code>
        </p>
        <div className="st-code-box">
          <code>{meta.checkCmd}</code>
          <button
            type="button"
            className="st-btn"
            onClick={copyCmd}
            data-umami-event="copy_troubleshoot_cmd"
          >
            {copied ? <Check size={13} /> : <Copy size={13} />}
            <span>{copied ? t.detail.copiedBtn : t.detail.copyBtn}</span>
          </button>
        </div>
      </section>

      <section className="st-card">
        <h2 className="st-section-title">{t.detail.ecosystemTitle}</h2>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 10 }}>
          <span style={{ fontSize: 13, color: "var(--text-muted)" }}>
            {isAI ? t.detail.ecosystemAiDesc : t.detail.ecosystemCloudDesc}
          </span>
          <a
            className="st-btn"
            href={isAI ? "https://price.ljhboard.cn" : "https://cloud.ljhboard.cn"}
            target="_blank"
            rel="noopener noreferrer"
            data-umami-event="crosslink_click"
          >
            <span>{isAI ? t.detail.visitPriceTape : t.detail.visitCloudTape}</span>
            <ExternalLink size={13} />
          </a>
        </div>
      </section>
    </div>
  );
}
