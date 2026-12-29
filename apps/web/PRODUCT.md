# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary users are developers and AI engineers mid-debug who hit HTTP 502/529/timeout from OpenAI, Anthropic, Google Gemini, Cursor, Cloudflare, GitHub, Stripe, or related providers and need 3-second confirmation of whether the official provider is degraded, plus 90-day SLA and MTTR lookup for provider evaluation.

Secondary audiences include SREs/platform teams comparing infrastructure reliability across providers and AI coding agents querying structured status via MCP, Markdown, or `/llms.txt`.

## Product Purpose

Provide a free, read-only, 7-locale (`en`, `zh`, `ru`, `ja`, `ko`, `es`, `de`) live status radar and permanent incident/SLA/MTTR archive across 26 verified AI and developer infrastructure providers at `https://status.ljhboard.cn`. Success means a developer confirms official outage vs. local network fault within 3 seconds and can audit 90-day uptime and historical incidents without vendor roll-off.

## Positioning

Unlike ephemeral vendor status pages that hide or roll off outages after 90 days, StatusTape normalizes 26 official status feeds into one permanent cross-provider incident archive, comparable 30/90/365-day SLA and MTTR rankings, local-vs-official `curl` triage commands, and agent-ready Markdown/RSS/Atom/MCP endpoints.

## Operating Context

Opened in a browser tab during active debugging or vendor selection across bright desktop offices and low-light IDE sessions (must support light, system, and dark themes cleanly). First viewport on `/` leads with a category matrix view grouping services into 4 clear domains (`AI & Models`, `Dev Infra`, `Cloud`, `Payments & Collab`) while surfacing active outage alerts immediately.

## Capabilities and Constraints

- Astro 5 static 7-locale site (`en`, `zh`, `ru`, `ja`, `ko`, `es`, `de`, including Latin, Cyrillic, and CJK scripts) + React 19 interactive islands + Go read-only JSON API (`/api/v1/live-status.json` < 10 KB, `/api/v1/services`, `/api/v1/incidents`, `/api/v1/rankings`).
- Interactive controls use Radix UI (`@radix-ui/react-select`, `@radix-ui/react-dropdown-menu`) — never raw browser `<select>` elements; SSR-populated defaults must prevent blank pre-hydration flashes; self-hosted fonts; full SEO/GEO markup (`hreflang`, JSON-LD, `/llms.txt`, Markdown negotiation); `/internal/` must never be exposed publicly.
- 6 canonical service statuses (`operational`, `degraded`, `partial_outage`, `major_outage`, `maintenance`, `unknown`).
- Strict 2C2G ECS budget (lightweight CSS/JS, fast first paint, no heavy WebGL bloat).

## Brand Commitments

Name: **StatusTape** (`https://status.ljhboard.cn`). Independent visual exploration is explicitly requested — do not copy CloudTape or PriceTape's existing visual look; maintain subtle footer crosslinks to `cloud.ljhboard.cn` and `price.ljhboard.cn` only.

## Evidence on Hand

- Live 26-source collection verified (`26/26 OK`), including real active degradations on Cloudflare (481 components) and Twilio (232 components) and archived incident histories across OpenAI, Anthropic, GitHub, Stripe, etc.
- Complete 7-locale UI copy in `apps/web/src/i18n/dict.ts` and service metadata/FAQ/curl commands in `apps/web/src/lib/serviceMeta.ts`.

## Product Principles

- Three-second triage truth: active disruptions and abnormal components surface immediately without digging.
- Honest status semantics: failed upstream checks never fake "Operational".
- High-trust permanence: every major incident and 90-day SLA trend stays inspectable and comparable.
- Accessible across 7 scripts (Latin, Cyrillic, CJK) and light/dark environments.

## Accessibility & Inclusion

WCAG AA contrast across light and dark modes, full keyboard navigation on Radix controls, tabular numerals for uptime/MTTR, and semantic status indicators that never rely on color alone.
