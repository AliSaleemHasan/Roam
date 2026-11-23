---
id: issue-024
title: Implement failure classifier, checkpoints, and native session resume
parent: issue-023
branch: issue/issue-023
deps: [issue-023]
source_tasks: [task-011]
domain: api
---

# issue-024: Implement failure classifier, checkpoints, and native session resume

## Intent
Guarantee fault tolerance when an agent hits a token limit, HTTP 429, crash, or user stop by persisting durable checkpoints (tracked + untracked git snapshots) and supporting native same-agent resume.

## Inputs
- `issue-023` (`internal/session/engine.go`), `issue-010` (`internal/vcs/snapshot.go`)

## Outputs
- `internal/session/checkpoint.go`, `internal/session/resume.go`

## Sub-tasks
1. Wire the failure classifier into `SessionEngine` so recoverable failures (`TOKEN_LIMIT`, `RATE_LIMITED_429`, `NETWORK_ERROR`, `PROCESS_CRASH`, `USER_STOPPED`) immediately snapshot worktree state (`CaptureSnapshot`) and write a `checkpoints` row.
2. Transition paused sessions cleanly to `paused_resumable` and emit `event.checkpoint` + `event.status`.
3. Implement `Resume(ctx, sessionID, overridePrompt)` restoring `native_session_id` (or re-seeding saved conversation history) inside the preserved worktree.

## Acceptance criteria
- [ ] Simulated `TOKEN_LIMIT` or abrupt process crash saves a checkpoint with tracked diff + untracked files and transitions to `paused_resumable`.
- [ ] Calling `Resume` continues in the same worktree without resetting or losing prior edits.
- [ ] Graceful `Stop()` flushes a checkpoint before exiting the session goroutine.

## Test strategy
Unit tests in `internal/session/checkpoint_test.go` triggering simulated mid-edit failures and verifying checkpoint rows and native resume continuation.
