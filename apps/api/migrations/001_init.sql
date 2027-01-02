-- StatusTape PostgreSQL 18 schema (6 core tables)

CREATE TABLE IF NOT EXISTS services (
    slug TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    connector_type TEXT NOT NULL,
    endpoint_url TEXT NOT NULL,
    incidents_url TEXT NOT NULL DEFAULT '',
    official_url TEXT NOT NULL,
    relay_mode TEXT NOT NULL DEFAULT 'cf_worker',
    interval_seconds INT NOT NULL DEFAULT 300,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    overall_status TEXT NOT NULL DEFAULT 'unknown',
    status_description TEXT NOT NULL DEFAULT '',
    active_incident_count INT NOT NULL DEFAULT 0,
    last_checked_at TIMESTAMPTZ,
    last_ok_at TIMESTAMPTZ,
    last_changed_at TIMESTAMPTZ,
    consecutive_failures INT NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS service_components (
    service_slug TEXT NOT NULL REFERENCES services(slug) ON DELETE CASCADE,
    component_key TEXT NOT NULL,
    name TEXT NOT NULL,
    group_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'unknown',
    position INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (service_slug, component_key)
);

CREATE TABLE IF NOT EXISTS incidents (
    id BIGSERIAL PRIMARY KEY,
    service_slug TEXT NOT NULL REFERENCES services(slug) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL,
    impact TEXT NOT NULL DEFAULT 'none',
    status TEXT NOT NULL DEFAULT 'investigating',
    started_at TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    duration_minutes INT NOT NULL DEFAULT 0,
    affected_components JSONB NOT NULL DEFAULT '[]'::jsonb,
    official_url TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    is_indexable BOOLEAN NOT NULL DEFAULT FALSE,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (service_slug, external_id)
);

CREATE INDEX IF NOT EXISTS idx_incidents_service_started ON incidents (service_slug, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_incidents_indexable ON incidents (is_indexable, started_at DESC);

CREATE TABLE IF NOT EXISTS incident_updates (
    id BIGSERIAL PRIMARY KEY,
    incident_id BIGINT NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    external_update_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'investigating',
    body TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (incident_id, external_update_id)
);

CREATE TABLE IF NOT EXISTS daily_rollups (
    service_slug TEXT NOT NULL REFERENCES services(slug) ON DELETE CASCADE,
    day_utc DATE NOT NULL,
    downtime_minutes INT NOT NULL DEFAULT 0,
    degraded_minutes INT NOT NULL DEFAULT 0,
    incident_count INT NOT NULL DEFAULT 0,
    worst_impact TEXT NOT NULL DEFAULT 'none',
    uptime_pct NUMERIC(6,3) NOT NULL DEFAULT 100.000,
    PRIMARY KEY (service_slug, day_utc)
);

CREATE TABLE IF NOT EXISTS poll_runs (
    id BIGSERIAL PRIMARY KEY,
    service_slug TEXT NOT NULL REFERENCES services(slug) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    duration_ms INT NOT NULL DEFAULT 0,
    http_status INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'ok',
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_poll_runs_started ON poll_runs (started_at DESC);

ALTER TABLE services ADD COLUMN IF NOT EXISTS last_relay_fallback_at TIMESTAMPTZ;
ALTER TABLE poll_runs ADD COLUMN IF NOT EXISTS used_fallback BOOLEAN NOT NULL DEFAULT FALSE;
