# StatusTape Design System (`DESIGN.md`)

- **World**: Modular Studio Telemetry (Stitch Scheme A, `projects/6957892148014722762`, sibling visual family to FreeTape)
- **Mode**: Operate (developer 3-second outage triage, 24-day pulse scan, and 90-day SLA/MTTR lookup)
- **Themes**: Light-first architectural dot-grid studio (`data-theme="light"` default) + Low-glare dark dot-grid (`data-theme="dark"`) + System auto

## Color Tokens

| Role | Light (`:root`, default) | Dark (`[data-theme="dark"]`) |
|---|---|---|
| Canvas Ground (`--bg` / `--bg-dot`) | `#F5F7FA` / `#CBD5E1` (18px dot grid) | `#0E131B` / `#1E293B` (18px dot grid) |
| Surface (`--surface`) | `#FFFFFF` | `#141B26` |
| Subtle Surface (`--surface-subtle`) | `#F8FAFC` | `#192231` |
| Hairline Border (`--border`) | `#E2E8F0` | `#243042` |
| Primary Ink (`--text`) | `#0F172A` | `#F1F5F9` |
| Accent / Active Pill (`--accent`) | `#0F172A` | `#F1F5F9` |
| Cobalt Action (`--cobalt` / `--cobalt-bg`) | `#1D4ED8` / `#EFF6FF` | `#60A5FA` / `rgba(59,130,246,0.14)` |
| Operational (`--st-op` / `--st-op-bar`) | `#065F46` / `#059669` | `#34D399` / `#10B981` |
| Degraded (`--st-deg` / `--st-deg-bar`) | `#92400E` / `#D97706` | `#FBBF24` / `#F59E0B` |
| Major Outage (`--st-maj` / `--st-maj-bar`) | `#B91C1C` / `#DC2626` | `#F87171` / `#EF4444` |

## Typography & Geometry
- **UI Sans**: Self-hosted `@fontsource/inter` (Latin + Cyrillic) + cross-OS CJK fallback.
- **Tabular Data**: Self-hosted `@fontsource/jetbrains-mono` with `font-variant-numeric: tabular-nums` on all SLA percentages, MTTR, incident counts, and domain chips.
- **Corners**: `12px` (`--radius-xl`) on floating topbar, modular panels, and footer; `8px` (`--radius`) on inputs, buttons, and alert chips; `4px` (`--radius-sm`) on compact status badges.

## Layout & Signature Telemetry
- **Floating Studio Shell**: `max-width: 1440px`, sticky `56px` rounded-xl white topbar with 4-bar StatusTape SVG mark, `status.ljhboard.cn` chip, solid-ink active nav pill, live status pill, Radix `LocaleSwitcher`, and 3-mode `ThemeToggle`.
- **Unified Positioning & Alert Bar**: Single modular card combining `<h1>` + subtitle, inline amber active outage chips (or green all-operational pill), search box, and `Issues only` toggle.
- **12-Column Modular Grid (`8fr / 4fr`)**:
  - Left 8 columns: Top 2-col row (`AI & Models` │ `Cloud` + `Payments & Collab`) + bottom full-width `Dev Infra` 2-col matrix with 3-state bar legend.
  - Right 4 columns: Dynamic 90-day SLA/MTTR summary card + cobalt Quick Compare CTA, recent cross-provider RSS incidents, and 3-button Feeds & Read-Only MCP card (`/rss.xml`, `/atom.xml`, `POST /mcp`).
