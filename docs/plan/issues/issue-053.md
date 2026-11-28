---
id: issue-053
title: Rebuild embedded PWA and add phone session E2E verification
parent: null
branch: issue/issue-053
deps: [issue-050, issue-052]
source_tasks: [task-028]
domain: test
---

# issue-053: Rebuild embedded PWA and add phone session E2E verification

## Intent

Rebuild the embedded PWA bundle (`internal/webui/dist`) and `bin/roam` with the new Projects and Sessions UI, and verify the full end-to-end flow (capabilities with `workspace_roots` -> create project -> start session -> live UI rendering) against the real binary and headless Chrome.

## Inputs

- `docs/plan/phone-sessions-plan.md`
- `Makefile`
- `cmd/roam/pair_e2e_test.go`
- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`

## Deliverables

- Add a new E2E test (`cmd/roam/session_start_e2e_test.go`) verifying that a paired client over `roam up --lan --bind-lan` can fetch `/api/v1/capabilities` (with `workspace_roots`), `POST /api/v1/projects`, and `GET /api/v1/projects` / `GET /api/v1/sessions` with the embedded PWA built via `-tags embedweb`.
- Rebuild `web/dist` -> `internal/webui/dist` -> `bin/roam` (`make build-pwa`).
- Verify `verify-roam` Chrome CDP UI E2E passes on both mobile (`390x844`) and desktop (`1280x800`) viewports with zero console/page errors.

## Acceptance Criteria

- [ ] `make build-pwa` updates `internal/webui/dist` and `bin/roam`.
- [ ] `go test -race -tags embedweb -count=1 ./cmd/roam ./internal/server ./internal/webui` passes including `cmd/roam/session_start_e2e_test.go`.
- [ ] `npm --prefix web test -- --run` and `verify-roam` Chrome UI E2E pass.
