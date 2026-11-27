---
id: issue-038
title: Build deterministic fake-agent binary for ACP and PTY failure tests
parent: null
branch: issue/issue-038
deps: [issue-019, issue-020]
source_tasks: [task-017]
domain: test
---

# issue-038: Build deterministic fake-agent binary for ACP and PTY failure tests

## Intent
Create a fast, zero-cost, deterministic Go test agent (`testdata/fake-agent`) supporting both ACP JSON-RPC and PTY CLI modes with scripted flags for file edits, native permission prompts, token-limit failures, and `SIGKILL` crashes.

## Inputs
- `issue-035` (`cmd/roam/`), `issue-019` (`internal/agent/acp.go`), `issue-020` (`internal/agent/pty.go`)

## Outputs
- `testdata/fake-agent/main.go`

## Sub-tasks
1. Implement `--mode=acp` speaking stdio JSON-RPC 2.0 (session ID emission, streaming chunks, `ui.show_code_blob` calls, native permission callback request, and `--resume` support).
2. Implement `--mode=pty` emitting streamed terminal lines, interactive `Allow? [y/N]` prompt, and deterministic file writes in the working directory.
3. Add failure-injection flags (`--fail-after-edit=token_limit`, `--fail-after-edit=crash`) that create both a tracked edit and a new untracked file before failing.

## Acceptance criteria
- [ ] `go build ./testdata/fake-agent` compiles cleanly in < 1s with zero external API calls.
- [ ] ACP and PTY modes execute deterministically with both happy-path and permission-prompt scenarios.
- [ ] Failure-injection flags write tracked + untracked edits before triggering `TOKEN_LIMIT` or abrupt exit.

## Test strategy
Unit smoke test in `testdata/fake-agent/main_test.go` running both ACP and PTY scenarios in `t.TempDir()`.
