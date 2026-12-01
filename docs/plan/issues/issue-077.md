---
id: issue-077
title: Drive real bin/roam up --lan daemon in browser UI E2E and verify populated Agent/Model selects
parent: null
branch: issue/issue-077
deps: [issue-076]
source_tasks: [task-003]
domain: ui
---

# issue-077: Drive real bin/roam up --lan daemon in browser UI E2E and verify populated Agent/Model selects

## Intent

`.agents/skills/verify-roam/scripts/ui-e2e.mjs` previously served `web/dist/` on a static HTTP server whose `/api/v1/*` routes returned `404`, so browser verification never exercised the real `bin/roam` backend, real pairing, real auto-discovery, or real populated Agent/Model `<select>` dropdowns. Driving the real compiled `./bin/roam up --lan` binary (`-tags embedweb`) in headless Chrome with real clicks and asserting populated dropdowns guarantees the user-visible UI actually works end-to-end.

## Inputs

- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`
- `.agents/skills/verify-roam/scripts/control-roam.sh`
- `bin/roam` built via `make build-pwa` (`-tags embedweb`)
- `web/src/pages/NewSessionForm.tsx` and `web/src/pages/SessionsPanel.tsx`

## Outputs

- `.agents/skills/verify-roam/scripts/ui-e2e.mjs` launches the real `./bin/roam up --lan --addr 127.0.0.1:<port> --config-dir <scratch>` binary for `web` scenarios (reusing an isolated temp workspace root + real git repo), pairs via the real `/pair/<token>` URL, creates a project via real UI clicks on the **Projects** tab, navigates back to **Sessions**, asserts zero `404` / error banners, asserts the **Agent** `<select>` includes `agy (acp)` (when `agy` is on `PATH`) and the **Model** `<select>` is enabled and populated with real discovered models (`options.length > 0`), clicks **Connect / Scan** and **Scan again** (`POST /api/v1/capabilities/rescan` -> `200 OK`), selects a real model, and captures desktop (`1280x800`) and mobile (`390x844`) PNG screenshots.
- Rebuilt `bin/roam` (`make build-pwa`) verified live via `.agents/skills/verify-roam/scripts/control-roam.sh ui -- all` with visually inspected screenshots.

## Sub-tasks

1. Update `.agents/skills/verify-roam/scripts/ui-e2e.mjs` to run the `web` browser scenarios against the real compiled `./bin/roam up --lan` daemon (with `-tags embedweb`), exercising real pairing, real project creation, real Sessions dropdown population, real **Scan again** click, and zero console/page/404 errors.
2. Run `make build-pwa` and `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir ... -- all` and visually inspect the captured desktop and mobile screenshots confirming the Model `<select>` is populated with real models.

## Acceptance criteria

- [ ] `control-roam.sh ui -- all` launches the real `./bin/roam up --lan` binary (not a static server returning `404` for `/api/v1/*`).
- [ ] In headless Chrome on both mobile (`390x844`) and desktop (`1280x800`), pairing, adding a project, viewing **Sessions**, and clicking **Scan again** succeed with zero console/page errors and zero `404` error banners.
- [ ] The **Agent** `<select>` and **Model** `<select>` in the real browser are enabled and populated with real discovered `agy` models (`options.length > 0`).
- [ ] Captured PNG screenshots survive cleanup and visually confirm the populated Model dropdown.

## Test strategy

Run `make build-pwa`, then execute `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- all` and visually inspect the resulting `web-sessions-desktop.png` and `web-sessions-mobile.png` screenshots plus `ui-report.json`.
