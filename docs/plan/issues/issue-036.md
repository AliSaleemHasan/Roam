---
id: issue-036
title: Build static public landing page and install guide in site/
parent: null
branch: issue/issue-036
deps: [issue-002]
source_tasks: [task-016]
domain: ui
---

# issue-036: Build static public landing page and install guide in site/

## Intent
Create the air-gapped static public website in `site/` (deployable free to GitHub Pages or Cloudflare Pages) showcasing Roam's 1-command local-first setup, architecture highlights, and copyable install commands.

## Inputs
- `docs/plan/plan.md` §1, §3, §11
- `issue-002` (repo structure)

## Outputs
- `site/package.json`, `site/index.html`, `site/src/`

## Sub-tasks
1. Scaffold a lightweight static Vite + Tailwind site in `site/` with zero runtime backend calls or external trackers.
2. Build the landing page explaining the 4 core differentiators (single binary + `tsnet`, cross-model checkpoint resume, any agent/LLM/forge, mobile-native rich blocks) with responsive mobile/desktop layout.
3. Add a crisp 3-step quickstart section (`download` -> `roam up` -> `scan QR over Tailscale`) with one-click copy buttons.

## Acceptance criteria
- [ ] `site/` builds cleanly into static HTML/CSS/JS with zero network dependencies on any backend.
- [ ] Layout is responsive across 390px mobile and 1440px desktop viewports with keyboard-accessible navigation.
- [ ] Copy buttons copy install/CLI commands and provide visible confirmation.

## Test strategy
Build check (`npm run build` in `site/`) and smoke verification that generated HTML/assets have zero broken internal links.
