---
id: issue-066
title: Auto-discover, persist YAML, and wire catalog on roam up
parent: issue-065
branch: issue/issue-065
deps: [issue-065]
source_tasks: [task-001]
domain: api
---

# issue-066: Auto-discover, persist YAML, and wire catalog on roam up

## Intent

`roam up` currently loads only static `agents.yaml` and `providers.yaml` and discards its `DiscoveryCache`, leaving `/api/v1/capabilities` empty on fresh setups. Running bounded discovery on every `roam up`, persisting the merged YAML atomically, and wiring the merged bundle into both `APIDeps` and `SessionEngine` makes local models and installed agents work automatically.

## Inputs

- `cmd/roam/up.go` (`serveUp`, `startDiscovery`, `sessionProviders`)
- `cmd/roam/manage.go` (`writeValidatedYAML`)
- `internal/discovery` (`NewScanner`, `MergeBundle`) from `issue-065`
- `internal/config` (`LoadDir`, `AgentsFile`, `ProvidersFile`)

## Outputs

- A startup discovery-and-merge helper called in `serveUp` that scans local providers (Ollama/LM Studio) and `PATH` agents (including generic ACP model discovery), merges via `discovery.MergeBundle`, and atomically writes validated `agents.yaml` and `providers.yaml` (`0o600`) when entries exist and differ from disk.
- `sessionProviders(merged)` and `server.APIDeps` (`Agents`, `Providers`) wired from the merged startup bundle rather than raw static YAML.
- A concise, secret-free startup summary printed on `stdout` naming configured agent/provider counts and model counts (or a one-line hint when none are found).
- Tests in `cmd/roam/up_discovery_test.go`.

## Sub-tasks

1. Extract a testable startup sync helper in `cmd/roam/` that runs a bounded `discovery.Scanner`, merges with `config.LoadDir`, and persists changed `agents.yaml`/`providers.yaml` atomically via `writeValidatedYAML` (logging a warning to `stderr` on write failure instead of aborting `roam up`).
2. Wire the merged bundle into `sessionProviders` and `server.APIDeps` in `serveUp`, and print a concise startup summary to `stdout`.
3. Add tests in `cmd/roam/up_discovery_test.go` using an `httptest.Server` local `/v1/models` fake and a fake ACP `PATH` agent to verify YAML creation, exact model lists, user-override preservation, and `/api/v1/capabilities` output.

## Acceptance criteria

- [ ] Starting `roam up` against an empty config dir with a reachable local `/v1/models` server creates `providers.yaml` (`0o600`) and exposes its exact models in `GET /api/v1/capabilities`.
- [ ] Starting `roam up` with an ACP agent on `PATH` creates `agents.yaml` with that agent's exact discovered `models` and preserves existing manual YAML entries on subsequent restarts.
- [ ] `roam up` prints a concise startup summary (or actionable hint when nothing is detected) containing no secrets.
- [ ] `go test -race ./cmd/roam/...` passes.

## Test strategy

Add `cmd/roam/up_discovery_test.go` with an injectable discovery scanner seam, verifying fresh creation, exact model propagation, idempotent re-runs, write-failure resilience, and `GET /api/v1/capabilities`. Run `go test -race ./cmd/roam/...`.
