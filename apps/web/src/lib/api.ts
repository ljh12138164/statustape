export interface DailyRollupDTO {
  day_utc: string;
  downtime_minutes: number;
  degraded_minutes: number;
  incident_count: number;
  worst_impact: string;
  uptime_pct: number;
}

export interface ComponentDTO {
  component_key: string;
  name: string;
  group_name?: string;
  status: string;
  position: number;
  updated_at: string;
}

export interface IncidentUpdateDTO {
  id?: number;
  external_update_id: string;
  status: string;
  body: string;
  created_at: string;
}

export interface IncidentDTO {
  id: number;
  service_slug: string;
  service_name?: string;
  category?: string;
  external_id: string;
  title: string;
  impact: string;
  status: string;
  started_at: string;
  resolved_at?: string;
  duration_minutes: number;
  affected_components: string[];
  official_url: string;
  summary: string;
  is_indexable: boolean;
  updated_at: string;
  updates?: IncidentUpdateDTO[];
}

export interface ServiceSummaryDTO {
  slug: string;
  name: string;
  category: "ai" | "dev" | "cloud" | "collab";
  official_url: string;
  overall_status: string;
  status_description: string;
  active_incident_count: number;
  last_checked_at?: string;
  last_ok_at?: string;
  last_changed_at?: string;
  last_relay_fallback_at?: string;
  probe_jitter?: boolean;
  uptime_30d: number;
  uptime_90d: number;
  incidents_30d: number;
  incidents_90d: number;
  mttr_minutes_90d: number;
  recent_days_30?: DailyRollupDTO[];
}

export interface ServiceDetailDTO {
  service: ServiceSummaryDTO;
  components: ComponentDTO[];
  daily_90d: DailyRollupDTO[];
  incidents: IncidentDTO[];
}

export interface LiveStatusSnapshotDTO {
  generated_at: string;
  total_services: number;
  operational: number;
  degraded_or_down: number;
  unknown: number;
  services: Array<{
    slug: string;
    overall_status: string;
    active_incident_count: number;
    last_checked_at?: string;
    probe_jitter?: boolean;
  }>;
  active_incidents: Array<{
    id: number;
    service_slug: string;
    service_name: string;
    title: string;
    impact: string;
    status: string;
    started_at: string;
    is_indexable: boolean;
  }>;
}

export interface RankingRowDTO {
  service_slug: string;
  service_name: string;
  category: string;
  overall_status: string;
  uptime_pct: number;
  incident_count: number;
  downtime_minutes: number;
  mttr_minutes: number;
}

const BUILD_API_BASE = (
  (import.meta.env.BUILD_API_BASE as string | undefined) ||
  (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env?.BUILD_API_BASE ||
  "http://127.0.0.1:8092"
).replace(/\/+$/, "");

const buildFetchCache = new Map<string, Promise<unknown>>();

export async function fetchBuildJSON<T>(path: string, fallback: T): Promise<T> {
  const url = `${BUILD_API_BASE}${path}`;
  let pending = buildFetchCache.get(url);
  if (!pending) {
    pending = (async () => {
      try {
        const ctrl = new AbortController();
        const timer = setTimeout(() => ctrl.abort(), 8000);
        const res = await fetch(url, { signal: ctrl.signal });
        clearTimeout(timer);
        if (!res.ok) {
          buildFetchCache.delete(url);
          return null;
        }
        return await res.json();
      } catch {
        buildFetchCache.delete(url);
        return null;
      }
    })();
    buildFetchCache.set(url, pending);
  }
  const data = await pending;
  return (data ?? fallback) as T;
}

export async function fetchLiveStatus(): Promise<LiveStatusSnapshotDTO | null> {
  try {
    const res = await fetch("/api/v1/live-status.json");
    if (!res.ok) return null;
    return (await res.json()) as LiveStatusSnapshotDTO;
  } catch {
    return null;
  }
}

export function formatDuration(mins: number): string {
  if (!mins || mins <= 0) return "<1m";
  if (mins < 60) return `${mins}m`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return m > 0 ? `${h}h ${m}m` : `${h}h`;
}

export function formatRelativeISO(iso?: string): string {
  if (!iso) return "—";
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return "—";
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return `${diffSec}s`;
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h`;
  return `${Math.floor(diffHr / 24)}d`;
}
