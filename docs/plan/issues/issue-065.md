---
id: issue-065
title: Probe exact ACP agent models and refresh discovered model lists
parent: null
branch: issue/issue-065
deps: []
source_tasks: [task-001]
domain: data
---

# issue-065: Probe exact ACP agent models and refresh discovered model lists

## Intent

Discovered CLI agents currently have an empty `Models` slice, and `MergeBundle` never refreshes a previously saved agent's or local provider's model list when available models change. Querying the exact model list generically via the standard ACP handshake (`session/new` `models.availableModels`)—with zero per-agent custom code and no fake `"default"` placeholder—and wiring `session/set_model` in `ACPAdapter` ensures the phone UI displays and selects the exact models each agent provides.

## Inputs

- `internal/discovery/probes.go` (`scanAgents`, `probeProvider`)
- `internal/discovery/merge.go` (`MergeBundle`, `cloneAgentSpec`, `cloneProviderSpec`)
- `internal/agent/acp_protocol.go` and `internal/agent/acp.go` (`StartSession`, `sessionNewResult`)
- `internal/discovery/scanner_test.go` and `internal/agent/acp_test.go`

## Outputs

- Generic ACP model probe in `internal/discovery` (bounded timeout) that runs `initialize` + `session/new` against discovered ACP agents, extracts exact model IDs from `models.availableModels` (never inventing a `"default"` fallback), and cleanly terminates the probe subprocess.
- `ACPAdapter.StartSession` in `internal/agent/acp.go` sends `session/set_model` when `req.ModelID` is non-empty so the exact model chosen in the UI is selected.
- `cloneAgentSpec` clones `Models`; `MergeBundle` refreshes `Models` on matching discovered ACP agents and local providers (`ID` + normalized `BaseURL`) when live discovery returns non-empty models, while preserving all other user-configured fields and retaining saved models when a server/agent is temporarily offline.
- Unit tests in `internal/discovery/scanner_test.go` and `internal/agent/acp_test.go`.

## Sub-tasks

1. Add `models.availableModels` parsing and `session/set_model` support in `internal/agent/acp_protocol.go` and `internal/agent/acp.go`, plus a generic bounded ACP model probe in `internal/discovery/probes.go` (no per-agent CLI flags or `"default"` fallback).
2. Update `cloneAgentSpec` and `MergeBundle` in `internal/discovery/merge.go` to clone `Models` and refresh `Models` for matching discovered ACP agents and local providers when live probes return non-empty models, without clobbering user overrides or offline entries.
3. Add unit tests in `internal/discovery/scanner_test.go` and `internal/agent/acp_test.go` using fake ACP stdio responses and fake `/v1/models` servers.

## Acceptance criteria

- [ ] Probing an ACP agent that returns `models.availableModels` populates `AgentSpec.Models` with those exact model IDs in order, with no synthetic `"default"` entry.
- [ ] `ACPAdapter.StartSession` sends `session/set_model` with `req.ModelID` when provided.
- [ ] `MergeBundle` refreshes `Models` for matching local providers and ACP agents when live probes return non-empty lists, while preserving user overrides and offline entries.
- [ ] `go test -race ./internal/discovery/... ./internal/agent/...` passes.

## Test strategy

Extend `internal/discovery/scanner_test.go` and `internal/agent/acp_test.go` with fake ACP stdio subprocesses and `httptest.Server` `/v1/models` fixtures, then run `go test -race -v ./internal/discovery/... ./internal/agent/...`.
