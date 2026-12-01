---
id: issue-075
title: Configure ACP subcommand args, realistic ACP probe timeout, and args refresh in discovery
parent: null
branch: issue/issue-075
deps: []
source_tasks: [task-001]
domain: data
---

# issue-075: Configure ACP subcommand args, realistic ACP probe timeout, and args refresh in discovery

## Intent

`knownAgents` in `internal/discovery/probes.go` registers ACP CLIs (`agy`, `opencode`, `goose`, `gemini`) with empty `args: nil` and probes them with the `500ms` localhost HTTP timeout. Launching bare `agy` starts its interactive TUI instead of `agy acp`, and a real `agy acp` `initialize` + `session/new` handshake takes ~`1.5s`. Adding each CLI's real ACP subcommand args, giving ACP probes a realistic `5s` default timeout separate from `500ms` HTTP probes, and backfilling empty `Args` in `MergeBundle` makes real ACP model discovery work reliably.

## Inputs

- `internal/discovery/probes.go` (`knownAgents`, `defaultProbeTimeout`)
- `internal/discovery/scanner.go` (`Options`, `Scanner`, `NewScanner`, `Scan`)
- `internal/discovery/merge.go` (`MergeBundle`)

## Outputs

- `knownAgents` includes real ACP stdio server args: `agy: ["acp"]`, `opencode: ["acp"]`, `goose: ["acp"]`, `gemini: ["--experimental-acp"]`.
- `Options.ACPProbeTimeout` (default `5 * time.Second`) in `internal/discovery/scanner.go`, passed to `probeACPAgentModels`, separate from `Options.ProbeTimeout` (`500ms` for localhost HTTP probes).
- `MergeBundle` backfills `Args` on an existing saved ACP agent when the saved agent has `len(Args) == 0` and the discovered ACP agent has non-empty `Args`, without overwriting custom non-empty user `Args`.
- Real integration test in `internal/discovery/real_acp_discovery_test.go` exercising the real `agy` binary on `PATH` (when installed) and `MergeBundle` args/model healing.

## Sub-tasks

1. Update `knownAgents` and add `defaultACPProbeTimeout = 5 * time.Second` in `internal/discovery/probes.go`, and wire `Options.ACPProbeTimeout` into `Scanner.Scan` in `internal/discovery/scanner.go`.
2. Update `MergeBundle` in `internal/discovery/merge.go` to backfill empty `Args` on matching ACP agents without clobbering non-empty user `Args`.
3. Verify against the real `agy` binary on `PATH` (`go test -race -v -run TestRealACPAgentDiscovery ./internal/discovery/...` and `go test -race -count=1 ./internal/discovery/...`).

## Acceptance criteria

- [ ] Running `Scanner.Scan` with default options against the real `agy` binary on `PATH` discovers `agy` with `Args: ["acp"]` and non-empty exact `Models` returned by `agy acp`.
- [ ] `Options.ACPProbeTimeout` defaults to `5s` while HTTP `Options.ProbeTimeout` stays `500ms`.
- [ ] `MergeBundle` backfills `Args: ["acp"]` and refreshes `Models` when an existing `agents.yaml` entry for `agy` has `Args: []` and `Models: []`, while preserving custom non-empty `Args`.
- [ ] `go test -race -count=1 ./internal/discovery/...` passes.

## Test strategy

Create `internal/discovery/real_acp_discovery_test.go` that probes the real `agy` binary on `PATH` (failing if `agy` is installed on `PATH` and returns empty models or empty args) and verifies `MergeBundle` args backfill and custom-args preservation. Run `go test -race -v ./internal/discovery/...`.
