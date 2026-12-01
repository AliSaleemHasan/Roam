---
id: issue-078
title: Unify agent model discovery across all CLI agents and forward --model in PTYAdapter
parent: null
branch: issue/issue-078
deps: []
source_tasks: [task-001]
domain: data
---

# issue-078: Unify agent model discovery across all CLI agents and forward --model in PTYAdapter

## Intent

Roam is a thin bridge and should discover models in the **same uniform way for every agent** with **zero per-agent custom code**. Currently `Scanner.Scan` only probes `ProtocolACP` agents and `MergeBundle` only refreshes `ProtocolACP` model lists, leaving non-ACP CLI agents (such as `grok`) with empty `Models`. Adding a single uniform `probeAgentModels` flow (protocol-native ACP handshake when `protocol == acp`, falling back to a single generic `<command> models` CLI probe with one generic line parser for all CLI agents), making `MergeBundle` refresh `Models` regardless of protocol, and forwarding `--model <req.ModelID>` in `PTYAdapter.StartSession` makes model listing uniform across all agents without any agent-specific special cases.

## Inputs

- `internal/discovery/probes.go`, `internal/discovery/acp_probe.go`, `internal/discovery/scanner.go`, `internal/discovery/merge.go`
- `internal/agent/pty.go` (`PTYAdapter.StartSession`)

## Outputs

- One unified `probeAgentModels(ctx, timeout, spec)` path in `internal/discovery/` with **zero per-agent conditionals** (no `if spec.ID == ...` checks):
  1. If `spec.Protocol == config.ProtocolACP`, run the generic ACP handshake (`initialize` + `session/new` -> `models.availableModels`).
  2. If that returns empty (or for any non-ACP CLI agent), run the generic `<spec.Command> models` subprocess (bounded by `timeout`, `NO_COLOR=1`, non-interactive) and parse model IDs with **one generic parser** (`ParseCLIModelIDs`) supporting:
     - tab-delimited `<id>\t<label>` lines (e.g. `agy models`),
     - bullet-prefixed `* <id> (default)` / `- <id>` lines (e.g. `grok models`),
     - plain single-token `<id>` lines,
     skipping blank lines, header/status lines (`...`, trailing `:`, multi-word prose), and deduplicating in order.
- `Scanner.Scan` runs `probeAgentModels` in parallel for every discovered agent (regardless of protocol).
- `MergeBundle` refreshes `Models` uniformly for every matching discovered agent (both ACP and PTY) when live discovery returns non-empty models, while preserving user overrides and offline entries.
- `PTYAdapter.StartSession` in `internal/agent/pty.go` forwards `--model <req.ModelID>` when `req.ModelID` is non-empty and `Args` does not already contain `--model` or `-m`.
- Real integration test `internal/discovery/uniform_model_discovery_test.go` exercising the real `agy` and `grok` binaries on `PATH` through the exact same `Scanner.Scan` path, plus `internal/agent/pty_model_test.go`.

## Sub-tasks

1. Implement the uniform `probeAgentModels` (ACP handshake + generic `<command> models` fallback with `ParseCLIModelIDs`), wire `Scanner.Scan` to probe all discovered agents uniformly, and remove the `ProtocolACP`-only guard in `MergeBundle` model refresh (zero per-agent code).
2. Update `PTYAdapter.StartSession` in `internal/agent/pty.go` to pass `--model <req.ModelID>` when `req.ModelID` is non-empty (unless `--model`/`-m` is already present in `Agent.Args`).
3. Verify against the real installed `agy` and `grok` binaries on `PATH` with `go test -race -count=1 -v ./internal/discovery/... ./internal/agent/...`.

## Acceptance criteria

- [ ] `Scanner.Scan` discovers exact real models for **both** real `agy` and real `grok` on `PATH` through the same uniform `probeAgentModels` pipeline with **zero** per-agent `if id == ...` code.
- [ ] `MergeBundle` refreshes `Models` for matching discovered agents of any protocol (ACP and PTY) while preserving user overrides and offline entries.
- [ ] `PTYAdapter.StartSession` forwards `--model <req.ModelID>` when `req.ModelID` is provided.
- [ ] `go test -race -count=1 ./internal/discovery/... ./internal/agent/...` passes.

## Test strategy

Create `internal/discovery/uniform_model_discovery_test.go` running `Scanner.Scan` against the real `agy` and `grok` binaries on `PATH` (no fake scripts!) and asserting both return exact non-empty models via the same uniform pipeline, plus `internal/agent/pty_model_test.go`. Run `go test -race -count=1 -v ./internal/discovery/... ./internal/agent/...`.
