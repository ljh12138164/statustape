import { useMemo, useState } from "react";
import { DICT } from "@/i18n/dict";
import { localizePath, type SupportedLocale } from "@/i18n/locales";
import { formatDuration, type ServiceSummaryDTO } from "@/lib/api";
import { Select } from "./Select";
import { StatusBadge } from "./StatusBadge";
import { UptimeHeatmap } from "./UptimeHeatmap";

interface Props {
  locale: SupportedLocale;
  services: ServiceSummaryDTO[];
}

const PRESETS: Array<{ label: string; slugs: string[] }> = [
  { label: "OpenAI vs Anthropic vs Gemini", slugs: ["openai", "anthropic", "gcp-gemini"] },
  { label: "GitHub vs Cloudflare vs Vercel", slugs: ["github", "cloudflare", "vercel"] },
  { label: "AWS vs DigitalOcean vs Supabase", slugs: ["aws", "digitalocean", "supabase"] },
  { label: "Cursor vs xAI vs Perplexity vs Groq", slugs: ["cursor", "xai", "perplexity", "groq"] },
];

export function CompareWorkspace({ locale, services }: Props) {
  const t = DICT[locale];
  const [selected, setSelected] = useState<string[]>(["openai", "anthropic", "gcp-gemini"]);

  const options = useMemo(
    () => services.map((s) => ({ value: s.slug, label: s.name })),
    [services],
  );

  const bySlug = useMemo(
    () => new Map(services.map((s) => [s.slug, s])),
    [services],
  );

  const setSlot = (idx: number, slug: string) => {
    setSelected((prev) => prev.map((v, i) => (i === idx ? slug : v)));
  };

  const rows = selected.map((slug) => bySlug.get(slug)).filter(Boolean) as ServiceSummaryDTO[];

  return (
    <div>
      <div className="st-card" style={{ marginBottom: 14 }}>
        <div style={{ fontSize: 12, color: "var(--text-dim)", marginBottom: 8 }}>{t.compare.presetsLabel}</div>
        <div className="st-pills" style={{ marginBottom: 12 }}>
          {PRESETS.map((p) => (
            <button
              key={p.label}
              type="button"
              className="st-pill"
              onClick={() => setSelected(p.slugs)}
            >
              {p.label}
            </button>
          ))}
        </div>

        <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
          {selected.map((slug, idx) => (
            <Select
              key={`${idx}-${slug}`}
              value={slug}
              onValueChange={(v) => setSlot(idx, v)}
              options={options}
              ariaLabel={`${t.compare.selectService} ${idx + 1}`}
            />
          ))}
        </div>
      </div>

      <div className="st-table-wrap">
        <table className="st-table">
          <thead>
            <tr>
              <th>{t.home.colService}</th>
              <th>{t.home.colStatus}</th>
              <th>{t.home.col30d}</th>
              <th>{t.home.col90d}</th>
              <th>{t.home.colIncidents}</th>
              <th>{t.home.colMttr}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((s) => (
              <tr key={s.slug}>
                <td>
                  <a href={localizePath(`/status/${s.slug}/`, locale)} style={{ fontWeight: 600 }}>
                    {s.name}
                  </a>
                </td>
                <td><StatusBadge status={s.overall_status} locale={locale} /></td>
                <td>
                  <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                    <UptimeHeatmap days={s.recent_days_30 || []} mini />
                    <span className="mono">{s.uptime_30d.toFixed(2)}%</span>
                  </div>
                </td>
                <td className="mono">{s.uptime_90d.toFixed(2)}%</td>
                <td className="mono">{s.incidents_90d}</td>
                <td className="mono">{s.mttr_minutes_90d > 0 ? formatDuration(s.mttr_minutes_90d) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
