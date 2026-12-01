---
id: issue-078
title: Discover grok CLI models via grok models, refresh PTY models, and pass --model in PTYAdapter
parent: null
branch: issue/issue-078
deps: []
source_tasks: [task-001]
domain: data
---

# issue-078: Discover grok CLI models via grok models, refresh PTY models, and pass --model in PTYAdapter

## Intent

`grok` is discovered as a `ProtocolPTY` agent, but `Scanner.Scan` only probes `ProtocolACP` agents and `MergeBundle` only refreshes `ProtocolACP` model lists, leaving `grok` with an empty `Models` dropdown in the UI. Running `grok models` during discovery, refreshing PTY agent `Models` in `MergeBundle`, and passing `--model <req.ModelID>` in `PTYAdapter.StartSession` makes `grok` models selectable and active end-to-end.

## Inputs

- `internal/discovery/probes.go` (`knownAgentDef`, `knownAgents`)
- `internal/discovery/scanner.go` (`Scanner.Scan`)
- `internal/discovery/merge.go` (`MergeBundle`)
- `internal/agent/pty.go` (`PTYAdapter.StartSession`)

## Outputs

- Bounded CLI model probe in `internal/discovery/` (e.g. `grok models`, parsing bullet lines `* <model-id> (default)` / `- <model-id>` in order, preserving exact model IDs without `(default)` suffix, bounded by `ACPProbeTimeout`).
- `Scanner.Scan` probes configured CLI model commands on discovered PTY agents (such as `grok`) in parallel with ACP probes.
- `MergeBundle` refreshes `Models` on matching discovered agents of any protocol (both ACP and PTY) when live discovery returns non-empty models, without overwriting user overrides or offline entries.
- `PTYAdapter.StartSession` passes `--model <req.ModelID>` when `req.ModelID` is non-empty and the configured args do not already specify `--model` or `-m`.
- Real integration test in `internal/discovery/real_grok_discovery_test.go` running against the real `grok` binary on `PATH` and unit/real test in `internal/agent/pty_model_test.go`.

## Sub-tasks

1. Add bounded CLI `models` subcommand probing for `grok` in `internal/discovery/` and wire it into `Scanner.Scan` and `MergeBundle`.
2. Update `PTYAdapter.StartSession` in `internal/agent/pty.go` to pass `--model <req.ModelID>` when `req.ModelID` is non-empty (unless `--model`/`-m` is already present in `Agent.Args`).
3. Verify against the real `grok` binary on `PATH` with `go test -race -count=1 -v ./internal/discovery/... ./internal/agent/...`.

## Acceptance criteria

- [ ] Running `Scanner.Scan` with default options against the real `grok` binary on `PATH` populates `grok`'s `Models` with the exact real models returned by `grok models` (e.g. `grok-4.7`, `grok-4.7-build-fast`, `grok-4.6`, `grok-4.5`), stripped of `(default)` annotations.
- [ ] `MergeBundle` refreshes `Models` on an existing saved `grok` (`protocol: pty`) entry when live discovery returns non-empty models, while preserving offline entries and user overrides.
- [ ] `PTYAdapter.StartSession` passes `--model <req.ModelID>` when `req.ModelID` is provided.
- [ ] `go test -race -count=1 ./internal/discovery/... ./internal/agent/...` passes.

## Test strategy

Create `internal/discovery/real_grok_discovery_test.go` running `Scanner.Scan` against the real `grok` binary on `PATH` (no fake scripts!) and testing `MergeBundle` PTY model refresh, plus `internal/agent/pty_model_test.go` verifying `--model` argument forwarding. Run `go test -race -count=1 -v ./internal/discovery/... ./internal/agent/...`.
