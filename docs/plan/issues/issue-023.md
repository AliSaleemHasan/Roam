---
id: issue-023
title: Build multi-project Session Engine pool, state machine, and 50ms flush
parent: null
branch: issue/issue-023
deps: [issue-005, issue-010, issue-020, issue-022]
source_tasks: [task-011]
domain: api
---

# issue-023: Build multi-project Session Engine pool, state machine, and 50ms flush

## Intent
Orchestrate concurrent agent sessions across multiple local projects in Go goroutines, managing worktree/lease lifecycle, session state transitions, and 50ms batched SQLite event flushes.

## Inputs
- `issue-005` (`internal/store/`), `issue-010` (`internal/vcs/`), `issue-020` (`internal/agent/`), `issue-022` (`internal/agent/`)

## Outputs
- `internal/session/engine.go`, `internal/session/batcher.go`

## Sub-tasks
1. Implement `SessionEngine` (`Create`, `SendInput`, `Stop`, `Get`) spawning isolated goroutines per active session and binding default `git worktree` (or `WriterLease` returning `409` on conflict when `use_worktree=false`).
2. Enforce valid state transitions (`running`, `waiting_permission`, `paused_resumable`, `completed`, `failed`) persisted to SQLite.
3. Implement a 50ms event batcher that streams chunks immediately to live subscribers while flushing chunks to SQLite every 50ms (and flushing blocks, permissions, checkpoints, and status immediately).

## Acceptance criteria
- [ ] Multiple sessions on different projects (or same project with worktrees) execute concurrently with `-race` enabled.
- [ ] Two concurrent non-worktree sessions on the same repo return `ErrWorkingTreeBusy`.
- [ ] Rapid chunk streams batch SQLite writes without losing ordering or stalling subscribers.

## Test strategy
Concurrency tests with `go test -race ./internal/session/...` using fake `AgentProvider` streams and `:memory:` SQLite.
