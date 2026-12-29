# StatusTape Design System (`DESIGN.md`)

- **World**: Concourse Split-Board (`signals-instruments-split-flap-concourse`, `seed:2d4b65f70664ef78`) + Inline 24-Day Uptime Telemetry
- **Mode**: Operate (developer 3-second outage triage & 90-day SLA/MTTR lookup)
- **Themes**: Dark-first low-glare graphite (`data-theme="dark"` default) + Anodized-aluminum light (`data-theme="light"`) + System auto

## Color Tokens

| Role | Dark (`[data-theme="dark"]`) | Light (`:root`) |
|---|---|---|
| Ground (`--bg`) | `#11151c` | `#e6ebf1` |
| Surface (`--surface`) | `#0a0d12` | `#ffffff` |
| Subtle Header (`--surface-subtle`) | `#161c26` | `#f1f4f8` |
| Hover (`--surface-hover`) | `#1b2330` | `#eef2f7` |
| Hairline Border (`--border`) | `#242d3b` | `#cbd5e1` |
| Header Bar (`--header-bg`) | `#0a0d12` | `#18202c` |
| Brand Mark (`--brand-bg`) | `#f59e0b` | `#f59e0b` |
| Primary Ink (`--text`) | `#eef2f6` | `#111827` |
| Operational (`--st-op` / `--st-op-bar`) | `#34d399` / `#22c55e` | `#15803d` / `#16a34a` |
| Degraded (`--st-deg` / `--st-deg-bar`) | `#fbbf24` / `#f59e0b` | `#b45309` / `#d97706` |
| Major Outage (`--st-maj` / `--st-maj-bar`) | `#f87171` / `#ef4444` | `#b91c1c` / `#dc2626` |

## Typography & Geometry
- **UI Sans**: Self-hosted `@fontsource/inter` (Latin + Cyrillic) + cross-OS CJK fallback (`PingFang SC`, `Hiragino Sans GB`, `Microsoft YaHei`, `Noto Sans CJK/JP/KR`).
- **Tabular Data**: Self-hosted `@fontsource/jetbrains-mono` with `font-variant-numeric: tabular-nums` on all uptime percentages, MTTR, incident counts, and timestamps.
- **Corners**: Crisp `4px` architectural radii on panels, buttons, inputs, and alerts; full pill (`999px`) reserved strictly for status/impact badges.

## Layout & Signature Telemetry
- **Full-Width Shell**: `max-width: 1320px`, zero left sidebar rail; sticky `54px` Concourse topbar with amber `ST` mark, navigation, live `operational/total` counter, Radix `LocaleSwitcher`, and 3-mode `ThemeToggle`.
- **62/38 Asymmetric Split-Board (`/`)**:
  - Left column (`1.52fr`): `AI & Models` (7) + `Dev Infra` (12).
  - Right column (`1fr`): `Cloud` (2) + `Payments & Collab` (5) + `Recent Incident & RSS Stream` (latest cross-provider RSS/API incidents with `RSS` / `Atom` links).
- **Pixel-Locked Service Row**: `grid-template-columns: minmax(110px, 1fr) 86px 60px auto` — `[status dot + name] | [24-day vertical uptime bar strip] | [right-aligned tabular 90d %] | [localized status pill]`. Fixed `60px` percentage track prevents `100.00%` from shifting adjacent uptime bars.
- **Craft Rules**: Full `1px` borders on alerts (no one-sided colored stripes), no eyebrow kickers, no nested boxed cards, Radix UI for all selects/dropdowns.
