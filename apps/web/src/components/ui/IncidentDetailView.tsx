import { useEffect, useState } from "react";
import { ExternalLink } from "lucide-react";
import { DICT } from "@/i18n/dict";
import { localizePath, type SupportedLocale } from "@/i18n/locales";
import { formatDuration, type IncidentDTO } from "@/lib/api";
import { ImpactBadge } from "./StatusBadge";

interface Props {
  locale: SupportedLocale;
  initialIncident?: IncidentDTO | null;
}

export function IncidentDetailView({ locale, initialIncident = null }: Props) {
  const t = DICT[locale];
  const [incident, setIncident] = useState<IncidentDTO | null>(initialIncident);
  const [loading, setLoading] = useState(!initialIncident);

  useEffect(() => {
    if (initialIncident) return;
    const id = new URLSearchParams(window.location.search).get("id");
    if (!id) {
      setLoading(false);
      return;
    }
    fetch(`/api/v1/incidents/${encodeURIComponent(id)}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((data: { incident?: IncidentDTO } | null) => setIncident(data?.incident ?? null))
      .catch(() => {})
      .finally(() => setLoading(false));
  }, [initialIncident]);

  if (loading) {
    return <div className="st-card" style={{ color: "var(--text-muted)" }}>Loading…</div>;
  }

  if (!incident) {
    return <div className="st-card" style={{ color: "var(--text-muted)" }}>{t.incident.notFound}</div>;
  }

  return (
    <div>
      <div className="st-card">
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 8, marginBottom: 8 }}>
          <a href={localizePath(`/status/${incident.service_slug}/`, locale)} style={{ fontSize: 13, fontWeight: 600 }}>
            ← {incident.service_name || incident.service_slug}
          </a>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <ImpactBadge impact={incident.impact} locale={locale} />
            {incident.official_url && (
              <a
                className="st-btn"
                href={incident.official_url}
                target="_blank"
                rel="noopener noreferrer"
                data-umami-event="outbound_official"
                data-umami-event-service={incident.service_slug}
              >
                <span>{t.detail.officialPage}</span>
                <ExternalLink size={13} />
              </a>
            )}
          </div>
        </div>
        <h1 className="st-h1">{incident.title}</h1>
        <div className="st-kpi-grid" style={{ marginTop: 12, marginBottom: 0 }}>
          <div className="st-kpi">
            <div className="st-kpi-label">{t.incident.startedAt}</div>
            <div className="mono" style={{ fontSize: 13 }}>{incident.started_at.replace("T", " ").slice(0, 19)} UTC</div>
          </div>
          <div className="st-kpi">
            <div className="st-kpi-label">{t.incident.resolvedAt}</div>
            <div className="mono" style={{ fontSize: 13 }}>
              {incident.resolved_at ? `${incident.resolved_at.replace("T", " ").slice(0, 19)} UTC` : t.incident.ongoing}
            </div>
          </div>
          <div className="st-kpi">
            <div className="st-kpi-label">{t.incident.duration}</div>
            <div className="mono" style={{ fontSize: 13 }}>{formatDuration(incident.duration_minutes)}</div>
          </div>
          <div className="st-kpi">
            <div className="st-kpi-label">{t.incident.affectedComponents}</div>
            <div style={{ fontSize: 12.5 }}>
              {incident.affected_components?.length ? incident.affected_components.join(", ") : "—"}
            </div>
          </div>
        </div>
      </div>

      <section className="st-card">
        <h2 className="st-section-title">{t.incident.timelineTitle}</h2>
        <div className="st-timeline">
          {(incident.updates || []).map((u, idx) => (
            <div key={u.external_update_id || idx}>
              <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 3 }}>
                <strong style={{ fontSize: 12.5, textTransform: "capitalize" }}>{u.status}</strong>
                <span className="mono" style={{ fontSize: 12, color: "var(--text-dim)" }}>
                  {u.created_at.replace("T", " ").slice(0, 19)} UTC
                </span>
              </div>
              <p style={{ margin: 0, fontSize: 13, color: "var(--text-muted)", whiteSpace: "pre-wrap" }}>{u.body}</p>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
