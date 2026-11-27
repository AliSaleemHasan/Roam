# Code elevation — project and session REST handlers

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `internal/server/handlers_projects.go`, `internal/server/handlers_sessions.go`, `internal/server/cache.go`, `internal/server/router.go`, `go.mod`, and their immediate handler interfaces (`store.Store` list/get/create, `session.SessionEngine`, `vcs.VCS`, `config.ValidateWorkspacePath`)

## Summary
Reviewed the project, session, and diff handlers plus the 15s diff LRU against all 13 dimensions. The dominant risk was the diff cache: `singleflight` was keyed only by project id, so a git call that started before a path update could still answer a later `diff?stat=1` for the new directory. One 15s LRU and `singleflight` stay. List reads stay keyset-paginated in the store (default 50, cap 500), with no `SELECT *`, no query loop, and no transaction held across git. Paths outside `workspace_roots` still map to `403` `FORBIDDEN`. There is no subtype hierarchy in this scope (Liskov does not apply).

## Counts
- MUST-FIX found / applied: 1 / 1
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Performance and data access — in-flight diff ignored invalidation
- File: `internal/server/cache.go:63`
- Smell: `ReadCache.DiffStat` coalesced on `projectID` alone and ran git with the leader's request context. After `PATCH` updated the directory and `Invalidate` bumped the generation, a new `diff?stat=1` still joined that flight and received the previous directory's stats. Canceling the leader also failed every waiter with that caller's context error, so the stat was not cached.
- Change: The flight key is the generation plus the repo directory. A cached stat for a different directory is a miss. The shared git call uses `context.WithoutCancel` so the driver's own timeout still applies, but one reader's cancel does not abort the others. `putIfCurrent` still drops a result whose generation is no longer current. The 15s TTL, 128-entry LRU, and single cache stay.
- Status: applied (`86e5863`)

### [NICE-TO-HAVE] Error encapsulation — audio upload is accepted without reaching the engine
- File: `internal/server/handlers_sessions.go:258`
- Smell: `postSessionAudioInput` reads the multipart body, then stores only filename, MIME type, and size. The bytes are discarded. Text input goes through `Engine.SendInput`; audio checks the stored session status instead and never calls the engine. `agent.Input` only carries `Text`, so the live session cannot receive the clip through the current provider contract.
- Change: Not applied. The route still returns `202` with `accepted_event_id`, which is the contract this handler is tested against. Passing the bytes through needs an input field the agent interface does not have.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — `git init` bypasses the VCS timeout
- File: `internal/server/handlers_projects.go:348`
- Smell: `initGitRepository` runs `git init` in the handler with only the request context. The VCS driver bounds local git calls at 15s. Failure text, including command output, is returned as `500` `INTERNAL_ERROR` by `classifyAPIError`.
- Change: Not applied. Create still validates the directory with `ValidateWorkspacePath` before `git init`, and the init is not inside a database transaction.
- Status: deferred

### [NICE-TO-HAVE] Security anti-patterns — diff file path is constrained only by git
- File: `internal/server/handlers_projects.go:323`
- Smell: `file` is passed through to `Git.DiffFile`. The driver rejects an empty path and a NUL, not `..` or an absolute path. Current git exits non-zero for a path outside the work tree (checked with `git diff --` on `../`, an absolute path, and magic pathspecs), and that failure becomes `500` rather than `400`.
- Change: Not applied. Create and patch still reject a project path outside `workspace_roots` with `403` `FORBIDDEN`. Tightening `file` would be defense in depth on top of git, not a fix for a leak that succeeds today.
- Status: deferred

### [NICE-TO-HAVE] Performance and data access — diff TTL has no jitter
- File: `internal/server/cache.go:15`
- Smell: Entries expire at a fixed 15s. `Invalidate` also keeps a generation counter per project id for as long as the process runs. The stat cache itself is capped at 128 entries and is not unbounded.
- Change: Not applied. The issue requires this 15s TTL. Jitter or pruning the generation map would be a second policy on the same cache.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./internal/server/` — passed (`ok github.com/AliSaleemHasan/roam/internal/server`). No test files were edited.

A throwaway program, not committed, also checked three cache cases: two callers for the same repo still make one git call; a caller that arrives after `Invalidate` with a new directory does not join the old flight and does not receive the old stats; canceling the leader does not fail the follower or the git call.

## Follow-ups
- Carry multipart audio on the agent input contract and send it through the live engine. Do not drop the `202` event the route already stores.
- Bound `git init` with the VCS driver's local timeout instead of growing a second cache or holding a transaction across the command.
- No public API renames.
