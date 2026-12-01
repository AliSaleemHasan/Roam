---
id: issue-076
title: Use realistic ACP scan budget in roam up startup and rescan
parent: issue-075
branch: issue/issue-075
deps: [issue-075]
source_tasks: [task-002]
domain: api
---

# issue-076: Use realistic ACP scan budget in roam up startup and rescan

## Intent

`cmd/roam/up_discovery.go` caps startup and rescan discovery at `1.5s` overall and `500ms` per probe. Because real ACP servers like `agy acp` need ~`1.5s` for `initialize` + `session/new`, `roam up` cancels the probe right as it is responding and persists `models: []`. Raising the overall scan timeout to `6s` with a `5s` ACP probe timeout (keeping `500ms` for localhost HTTP probes) lets `roam up` and `POST /api/v1/capabilities/rescan` discover and persist real ACP models on the first run.

## Inputs

- `cmd/roam/up_discovery.go` (`startupDiscoveryTimeout`, `startupDiscoveryProbeTimeout`, `defaultStartupScanner`)
- `internal/discovery` (`Options.ACPProbeTimeout`) from `issue-075`

## Outputs

- `cmd/roam/up_discovery.go` configures `startupDiscoveryTimeout = 6 * time.Second`, `startupDiscoveryProbeTimeout = 500 * time.Millisecond` (HTTP), and `startupDiscoveryACPProbeTimeout = 5 * time.Second` (ACP) in `defaultStartupScanner()`.
- Real integration test `cmd/roam/real_up_discovery_test.go` running `serveUp` against an isolated temp config dir with the real host `PATH` (`agy`), verifying `agents.yaml` contains `args: [acp]` and non-empty `models`, `GET /api/v1/capabilities` exposes those exact models, and `POST /api/v1/capabilities/rescan` refreshes them.

## Sub-tasks

1. Update `startupDiscoveryTimeout` and `defaultStartupScanner()` in `cmd/roam/up_discovery.go` to pass `ACPProbeTimeout: 5 * time.Second` and use a `6 * time.Second` scan budget.
2. Verify with `go test -race -v -run TestRealUpDiscoversInstalledACPAgentModels ./cmd/roam/...` and `go test -race -count=1 ./cmd/roam/...`.

## Acceptance criteria

- [ ] Starting `serveUp` against an empty config dir on this machine (with real `agy` on `PATH`) writes `agents.yaml` containing `agy` with `args: [acp]` and non-empty `models`.
- [ ] `GET /api/v1/capabilities` and `POST /api/v1/capabilities/rescan` return `agy` with those exact real models.
- [ ] Starting `serveUp` with a pre-existing `agents.yaml` that has `agy` with `args: []` and `models: []` heals it to `args: [acp]` and non-empty `models`.
- [ ] `go test -race -count=1 ./cmd/roam/...` passes.

## Test strategy

Create `cmd/roam/real_up_discovery_test.go` driving real `serveUp` against an isolated temp config dir with real `PATH`, checking `agents.yaml`, `GET /api/v1/capabilities`, `POST /api/v1/capabilities/rescan`, and healing of stale `agents.yaml`. Run `go test -race -v ./cmd/roam/...`.
