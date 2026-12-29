# StatusTape Monorepo Guide & Coding Standards

## Architecture (Turborepo + pnpm Workspaces)
- `apps/api` (`@statustape/api`): Single Go binary serving the read-only JSON API, `/api/v1/live-status.json` (30s hot cache), RSS 2.0 (`/rss.xml`), Atom 1.0 (`/atom.xml`), `/llms.txt`, `/llms-full.txt`, Markdown mirrors (`Accept: text/markdown` & `*.md`), 7-locale Sitemaps, Streamable HTTP MCP server (`POST /mcp`, `GET /mcp/server-card`), and serial staggered status collector against PostgreSQL 18 (or in-memory store locally).
- `apps/web` (`@statustape/web`): Astro 5 static site (`output: "static"`) + React 19 interactive islands using unified Radix UI (`@radix-ui/react-select`, `@radix-ui/react-dropdown-menu`) + Lucide icons + self-hosted `@fontsource/inter` (Latin + Cyrillic) and `@fontsource/jetbrains-mono`.
- `deploy/`: Production ECS deployment bundle (`deploy/compose.yaml` + `deploy/server/*`, Nginx vhost `status.ljhboard.cn.conf`). Reuses existing `cloudtape-relay` (`?target=` + `X-Relay-Secret`).

## Non-Negotiable Standards
1. **Strict Serial Collection**: Keep `SCHEDULER_MAX_CONCURRENCY=1` with inter-service pauses. Never bypass WAF/Cloudflare challenges or CAPTCHAs.
2. **Failure Never Misreports Green**: Fetch/parse failures must NEVER set `overall_status = "operational"`; mark `unknown` on `consecutive_failures >= 2`.
3. **Permanent Archive & Thin-Content Guard**: Persist incidents idempotently by `(service_slug, external_id)`. Only incidents with `duration_minutes >= 5` or `impact IN ('minor','major','critical')` set `is_indexable = true` and enter sitemaps.
4. **7-Locale & Sitemap Consistency**: All 7 locales (`en`, `zh`, `ru`, `ja`, `ko`, `es`, `de`) and all 26 enabled slugs in `apps/api/config/services.yaml` must stay in 1:1 sync with `apps/web/src/i18n/locales.ts`, `dict.ts`, and `serviceMeta.ts` (enforced by `apps/web/test/seoSync.test.mjs`).
5. **Public Surface & MCP Security**: Never expose `/internal/*` in public nav, footer, `robots.txt`, or `sitemap.xml`. Keep `POST /mcp` strictly read-only, capped at 16 KiB body size, `Cache-Control: no-store`, `X-Robots-Tag: noindex`, with bounded DB read concurrency.
