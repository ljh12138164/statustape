import type { DailyRollupDTO } from "@/lib/api";

interface Props {
  days: DailyRollupDTO[];
  mini?: boolean;
}

export function UptimeHeatmap({ days, mini = false }: Props) {
  const count = mini ? 24 : 90;
  const safeDays = Array.isArray(days) ? days : [];
  const padded = safeDays.length >= count
    ? safeDays.slice(-count)
    : [
        ...Array.from({ length: count - safeDays.length }, () => null),
        ...safeDays,
      ];

  return (
    <div className={mini ? "st-heatmap-mini" : "st-heatmap"} role="img" aria-label={`${count}-day uptime strip`}>
      {padded.map((d, idx) => {
        if (!d) {
          return <span key={`e-${idx}`} className="st-bar" data-level="none" />;
        }
        const level = d.worst_impact && d.worst_impact !== "none" ? d.worst_impact : "none";
        const tip = `${d.day_utc}: ${d.uptime_pct.toFixed(2)}% (${d.incident_count} inc, ${d.downtime_minutes}m down)`;
        return <span key={d.day_utc} className="st-bar" data-level={level} title={tip} />;
      })}
    </div>
  );
}
