---
id: issue-020
title: Implement CLI/PTY YAML adapter with prompt relay and ANSI stream
parent: issue-019
branch: issue/issue-019
deps: [issue-019]
source_tasks: [task-009]
domain: api
---

# issue-020: Implement CLI/PTY YAML adapter with prompt relay and ANSI stream

## Intent
Build the Tier-2 universal CLI/PTY adapter (`creack/pty`) driven by 5-line local `agents.yaml` templates so any CLI coding agent (`agy`, `grok`, `t3code`, `aider`) works immediately with clean streaming and interactive prompt relay.

## Inputs
- `issue-019` (`internal/agent/provider.go`), `issue-006` (`internal/config/types.go`)

## Outputs
- `internal/agent/pty.go`

## Sub-tasks
1. Implement `PTYAdapter` launching configured binaries inside a `creack/pty` pseudo-terminal with restricted `env_allowlist` and clean `SIGINT`/`SIGKILL` shutdown on `Stop`.
2. Stream PTY output as `event.chunk` / `terminal` blocks and strip control noise where configured.
3. Detect optional YAML-configured `prompt_regex` patterns to emit `PermissionRequest` events and write the user's reply (`y\n`/`n\n` or text) back into the PTY stdin.

## Acceptance criteria
- [ ] Any CLI configured via `agents.yaml` spawns in a PTY, streams live stdout chunks, and accepts follow-up stdin input.
- [ ] Configured `prompt_regex` pauses/emits a permission event and forwards the decision to PTY stdin.
- [ ] `Stop()` cleanly terminates the subprocess group with zero orphan processes.

## Test strategy
Unit tests in `internal/agent/pty_test.go` spawning a lightweight Go test helper binary in a real PTY verifying streaming, prompt regex relay, and clean stop.
