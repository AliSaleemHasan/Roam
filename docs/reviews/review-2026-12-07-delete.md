# Code elevation — session delete

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `internal/server/handlers_sessions.go`, `internal/session/engine.go`, `internal/store/sessions.go`, `internal/store/store.go`, and their direct callers (`deleteSession`, `SessionEngine.Delete`, `SQLiteStore.DeleteSession`)

## Summary
Reviewed `DELETE /api/v1/sessions/{id}`. A missing row is 204 with an empty body. A paused row is deleted and the project row and directory stay. A running or `waiting_permission` row is stopped first; if the stored status is not then `paused_resumable`, `completed`, or `failed`, the handler returns detail exactly "Could not stop this session." and the row stays. `removeWorktree` runs only for a live session whose `useWorktree` is set, or for a stored row with a non-empty `worktree_path`. An in-place live session drops its writer lease and does not touch the project directory. There is no new migration.

Liskov and interface segregation do not apply: `Store.DeleteSession` is one method on the existing store, and there is no subtype. Open-closed does not bite: `sessionNeedsStop` and `sessionStopSettled` are the closed sets from the delete contract. Dependency inversion is unchanged. The session id stays a bound SQL argument. The route is on the authenticated API router. There is no new secret, HTML sink, or user-supplied fetch URL. `WorktreeManager.Remove` still rejects an empty, dotted, or slashed session id before it builds a path. One primary-key delete relies on the existing `ON DELETE CASCADE`. No transaction is held across the git worktree call. `DeleteSession` projects no extra columns.

The dominant risk was a refactor that would change 204, the fixed stop sentence, which directory is removed, or the schema. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — settled stop states are copied
- File: `internal/session/engine.go:489`, `internal/server/handlers_sessions.go:489`
- Smell: `sessionStopSettled` and `stopStatusSettled` each list `paused_resumable`, `completed`, and `failed`. They match today. If one gained a state, delete and stop would disagree about whether a refused pause leaves the row.
- Change: Not applied. The two switches are the contract's closed set, not a second policy. A shared helper would not remove a side effect.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — Delete does not share Resume's session lock
- File: `internal/session/engine.go:433`, `internal/session/engine.go:505`, `internal/session/resume.go:185`
- Smell: Resume and Handoff take `beginSessionOp`. Delete does not. It can drop the in-place writer lease, or remove a roam worktree, while Resume is still starting on that id. The in-place branch calls `dropWriterLease` rather than `releasePausedLease`. Dropping immediately is what lets the project be used again after the row is gone. Waiting for a paused run that never leaves would pin that lease to a deleted session. Calling the provider from this path would stop a session the stop contract leaves running.
- Change: Not applied. Taking the lock turns the overlap into `ErrInvalidTransition`. That is a 409 the frozen DELETE contract does not describe.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — a row still in `starting` is deleted as if the process were gone
- File: `internal/session/engine.go:291`, `internal/session/engine.go:449`
- Smell: `Create` inserts the running row and has already started the provider before it publishes `e.sessions`. `Stop` on a map miss only writes `paused_resumable`. Delete then treats that status as settled, removes a roam worktree, and deletes the row. `Create` can still publish the live session.
- Change: Not applied. Returning "Could not stop this session." from that window would leave the row, which changes the race result. The frozen contract does not describe `starting`. The same gap was left on the stop path.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 -timeout 180s -run 'TestDeletePausedSessionKeepsProject|TestDeleteUnknownSessionReturnsNoContent|TestDeleteRunningSessionWhenProviderCannotPause|TestDeleteRemovesWorktreeButNotProjectDirectory|TestProjectCRUDAndPathRelocationPreservesSessions|TestStopRunningSessionWithoutCheckpoint|TestStopWhenProviderCannotPause|TestStopAlreadyPausedSessionDoesNotRequireCheckpoint' ./internal/server/ ./internal/store/ ./internal/session/` — passed.

`internal/server` and `internal/store` ran the matching tests. `internal/session` compiled and had no test whose name matched the filter.

No test file was edited. No production file was edited. The delete contract is unchanged: a paused delete is 204 with an empty body and the project row and directory remain, an unknown id is 204 with an empty body, a refused pause returns detail "Could not stop this session." and leaves the running row, a roam worktree is removed only for the session that used one, and there is no new migration.

## Follow-ups
- Do not take `beginSessionOp` in Delete unless a 409 on overlap with Resume is an accepted contract change.
- Do not call the provider when the stored status is already paused, completed, or failed.
- Do not make `stopStoredSession` wait on `starting` from this path. That changes a DELETE that races Create.
