import { useEffect, useMemo, useState } from "react";
import { DICT } from "@/i18n/dict";
import { localizePath, type SupportedLocale } from "@/i18n/locales";
import { formatDuration, type RankingRowDTO } from "@/lib/api";
import { Select } from "./Select";
import { StatusBadge } from "./StatusBadge";

interface Props {
  locale: SupportedLocale;
  initialRows: RankingRowDTO[];
}

export function RankingsWorkspace({ locale, initialRows }: Props) {
  const t = DICT[locale];
  const [days, setDays] = useState("90");
  const [category, setCategory] = useState("all");
  const [rows, setRows] = useState<RankingRowDTO[]>(initialRows);

  useEffect(() => {
    let active = true;
    const qs = new URLSearchParams({ days });
    if (category !== "all") qs.set("category", category);
    fetch(`/api/v1/rankings?${qs.toString()}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (active && data && Array.isArray(data.rankings)) setRows(data.rankings);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [days, category]);

  const filtered = useMemo(
    () => (category === "all" ? rows : rows.filter((r) => r.category === category)),
    [rows, category],
  );

  return (
    <div>
      <div className="st-toolbar">
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8, alignItems: "center" }}>
          <Select
            value={days}
            onValueChange={setDays}
            ariaLabel={t.rankings.windowLabel}
            options={[
              { value: "30", label: t.rankings.days30 },
              { value: "90", label: t.rankings.days90 },
              { value: "365", label: t.rankings.days365 },
            ]}
          />
          <Select
            value={category}
            onValueChange={setCategory}
            ariaLabel={t.categories.all}
            options={[
              { value: "all", label: t.categories.all },
              { value: "ai", label: t.categories.ai },
              { value: "dev", label: t.categories.dev },
              { value: "cloud", label: t.categories.cloud },
              { value: "collab", label: t.categories.collab },
            ]}
          />
        </div>
      </div>

      <div className="st-table-wrap">
        <table className="st-table">
          <thead>
            <tr>
              <th>{t.rankings.colRank}</th>
              <th>{t.home.colService}</th>
              <th>{t.home.colStatus}</th>
              <th>{t.home.col90d}</th>
              <th>{t.home.colIncidents}</th>
              <th>{t.rankings.colDowntime}</th>
              <th>{t.home.colMttr}</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((row, idx) => (
              <tr key={row.service_slug}>
                <td className="mono">{idx + 1}</td>
                <td>
                  <a href={localizePath(`/status/${row.service_slug}/`, locale)} style={{ fontWeight: 600 }}>
                    {row.service_name}
                  </a>
                </td>
                <td>
                  <StatusBadge status={row.overall_status} locale={locale} />
                </td>
                <td className="mono">{row.uptime_pct.toFixed(3)}%</td>
                <td className="mono">{row.incident_count}</td>
                <td className="mono">{row.downtime_minutes > 0 ? formatDuration(row.downtime_minutes) : "0m"}</td>
                <td className="mono">{row.mttr_minutes > 0 ? formatDuration(row.mttr_minutes) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
