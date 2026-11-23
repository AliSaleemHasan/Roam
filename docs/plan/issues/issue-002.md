---
id: issue-002
title: Implement secret-redacting structured slog logger and Makefile
parent: issue-001
branch: issue/issue-001
deps: [issue-001]
source_tasks: [task-001]
domain: infra
---

# issue-002: Implement secret-redacting structured slog logger and Makefile

## Intent
Provide a shared JSON `slog` logger that automatically redacts known API key prefixes and registered secret values before any log line is written, plus a local `Makefile` for common dev targets.

## Inputs
- `issue-001` (`go.mod`, `cmd/roam/main.go`)

## Outputs
- `internal/logging/logger.go`, `internal/logging/redact.go`, `Makefile`

## Sub-tasks
1. Implement a `slog.Handler` wrapper in `internal/logging/` that redacts registered secret values and common token prefixes (`sk-`, `ghp_`, `glpat-`, `Bearer `) across message and attributes.
2. Add `NewLogger(w io.Writer, level slog.Level, secrets []string)` outputting structured JSON.
3. Add `Makefile` with `build`, `test`, `test-race`, and `vet` targets.

## Acceptance criteria
- [ ] JSON logs scrub registered secrets and `sk-`/`ghp_`/`glpat-` patterns in both messages and structured attributes.
- [ ] Non-secret strings pass through unchanged.
- [ ] `make test` and `make vet` pass with exit 0.

## Test strategy
Unit tests in `internal/logging/redact_test.go` verifying nested attributes, raw secret values, token prefixes, and clean JSON output.
