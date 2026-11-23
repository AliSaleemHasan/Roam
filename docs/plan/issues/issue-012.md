---
id: issue-012
title: Implement zero-token gh, glab, and tea CLI Forge drivers
parent: issue-011
branch: issue/issue-011
deps: [issue-011]
source_tasks: [task-005]
domain: api
---

# issue-012: Implement zero-token gh, glab, and tea CLI Forge drivers

## Intent
Allow developers who are already logged into local forge CLIs (`gh`, `glab`, `tea`) to inspect, comment on, and merge PRs without creating or pasting Personal Access Tokens.

## Inputs
- `issue-011` (`internal/forge/forge.go`)

## Outputs
- `internal/forge/cli_driver.go`, `internal/forge/resolver.go`

## Sub-tasks
1. Implement `CLIDriver` behind `Forge` shelling out to `gh`, `glab`, or `tea` with JSON output parsing and 15s command timeouts.
2. Implement a `ForgeResolver` that prefers an authenticated local CLI driver when no explicit API token is configured, falling back to `GoSCMDriver`.
3. Inject command runner interface for deterministic testing without requiring real `gh`/`glab`/`tea` binaries.

## Acceptance criteria
- [ ] `gh`, `glab`, and `tea` JSON outputs map cleanly into normalized `PR`, `Check`, and diff types.
- [ ] `ForgeResolver` chooses authenticated CLI first and falls back cleanly to `GoSCMDriver` when CLI is absent.
- [ ] Non-zero CLI exits surface clear sanitized error messages.

## Test strategy
Unit tests in `internal/forge/cli_driver_test.go` with mocked command runner outputs for `gh`, `glab`, and `tea`.
