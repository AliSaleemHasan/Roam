---
id: issue-070
title: Rebuild embedded PWA and add auto-discovery and connect E2E tests
parent: null
branch: issue/issue-070
deps: [issue-068, issue-069]
source_tasks: [task-005]
domain: test
---

# issue-070: Rebuild embedded PWA and add auto-discovery and connect E2E tests

## Intent

The Go binary embeds prebuilt frontend assets from `internal/webui/dist`. Rebuilding the embedded PWA and running a full end-to-end journey test proves that a fresh `roam up` auto-discovers local models, creates `providers.yaml`, supports rescan and UI-driven provider connection, and can start a session without manual YAML editing or restarts.

## Inputs

- `web/` UI changes from `issue-069`
- `cmd/roam/` startup discovery and live-reload API from `issue-066`, `issue-067`, `issue-068`
- `Makefile` (`build-pwa`)
- `cmd/roam/session_start_e2e_test.go`

## Outputs

- Rebuilt `internal/webui/dist` assets matching `web/` via `make build-pwa`.
- New E2E test in `cmd/roam/auto_discovery_e2e_test.go` exercising: fresh config dir + fake local `/v1/models` server -> `roam up` writes `providers.yaml` -> paired client fetches `GET /api/v1/capabilities` -> connects a second fake provider via `POST /api/v1/providers` -> rescans via `POST /api/v1/capabilities/rescan` -> starts a session against a discovered model.

## Sub-tasks

1. Run `make build-pwa` to rebuild `web/dist`, precompress assets, sync `internal/webui/dist`, and compile `bin/roam` with `-tags embedweb`.
2. Add `cmd/roam/auto_discovery_e2e_test.go` testing fresh startup auto-discovery, YAML persistence, `POST /api/v1/providers`, `POST /api/v1/capabilities/rescan`, and session creation with `-tags embedweb`.
3. Run the full Go test suite (`go test -race ./...` and `go test -tags embedweb ./cmd/roam/...`) and web test suite (`npm --prefix web test`).

## Acceptance criteria

- [ ] `make build-pwa` succeeds and `internal/webui/dist` contains the updated frontend bundle.
- [ ] `cmd/roam/auto_discovery_e2e_test.go` passes under `go test -tags embedweb -race ./cmd/roam/...`.
- [ ] The full test suite (`go test ./...` and `npm --prefix web test`) passes with zero regressions.

## Test strategy

Run `make build-pwa`, `go test -tags embedweb -race ./cmd/roam/...`, `go test ./...`, and `npm --prefix web test`.
