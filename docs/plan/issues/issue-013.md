---
id: issue-013
title: Build first-run auto-scanner for PATH agents, Ollama, CLIs, and repos
parent: null
branch: issue/issue-013
deps: [issue-007]
source_tasks: [task-006]
domain: infra
---

# issue-013: Build first-run auto-scanner for PATH agents, Ollama, CLIs, and repos

## Intent
Deliver zero-config first-run UX by scanning `$PATH` for known coding agents, probing localhost Ollama/LM Studio, detecting authenticated forge CLIs, and finding Git repos inside `workspace_roots`.

## Inputs
- `issue-007` (`internal/config/`)

## Outputs
- `internal/discovery/scanner.go`, `internal/discovery/probes.go`

## Sub-tasks
1. Scan `$PATH` (via injectable lookup) for known agents (`claude`, `codex`, `gemini`, `agy`, `grok`, `t3code`, `aider`, `opencode`, `goose`) and assign default ACP or PTY metadata.
2. Probe `http://localhost:11434/v1/models` (Ollama) and `http://localhost:1234/v1/models` (LM Studio) with short 500ms timeouts, plus check `gh`/`glab`/`tea` auth status.
3. Walk configured `workspace_roots` (bounded depth <= 3) to discover local `.git` repositories.

## Acceptance criteria
- [ ] Scanner completes in < 1 second even when local Ollama/LM Studio ports are closed.
- [ ] Discovered agents, models, forges, and repos merge with user-defined YAML without overwriting custom overrides.
- [ ] Repo scan stays strictly inside `workspace_roots` and respects max depth.

## Test strategy
Unit tests in `internal/discovery/scanner_test.go` using fake `$PATH` lookups, `httptest` mock Ollama server, and `t.TempDir()` repo trees.
