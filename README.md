# StatusTape

Read-only, 7-locale (`en`, `zh`, `ru`, `ja`, `ko`, `es`, `de`) live status radar and permanent incident/SLA archive for AI & developer infrastructure (`https://status.ljhboard.cn`).

## Quick Start
```bash
pnpm install
pnpm check
pnpm test
pnpm collect      # Run one live serial collection pass across all 26 services
pnpm dev          # Start Go API (:8092) + Astro (:4323)
pnpm build        # Build Go binary + 7-locale static Astro site
```
