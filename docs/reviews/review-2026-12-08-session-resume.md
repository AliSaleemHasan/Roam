# Code elevation — stored session resume

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `internal/session/resume.go`, `internal/session/engine.go`, `internal/agent/acp.go`, `internal/agent/acp_protocol.go`, `internal/agent/provider.go`, `internal/agent/pty.go`, `internal/server/handlers_sessions.go`, `internal/server/handlers_projects.go` (`0542722fbd4cde42b5da84e7045f066b368a9993..HEAD`)

## Summary
Reviewed the stored-resume path against all 13 dimensions. A row that is not in the engine map is attached as `paused_resumable`, then resumed. ACP calls `session/resume` when `sessionCapabilities.resume` is a JSON object, otherwise `session/load` when `loadSession` is true, and drops `session/update` notifications while that load is in flight. Neither capability, and PTY resume, returns `CAPABILITY_UNSUPPORTED`. A load or resume RPC error after initialize returns `SESSION_GONE`. Either kind starts one session whose prompt is the checkpoint brief, bounded by the existing handoff limit, plus the override. Spawn and initialize failures stay the provider error and do not start a second process. Missing agent, missing or outside folder, and spawn failure map to the resume sentences. Pairing auth is unchanged. No query loop and no transaction held across agent IO.

The dominant risk is a drive-by that branches on agent id, stores replayed load updates, or starts a second process after spawn or initialize fails. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — a cancelled resume is labeled session gone
- File: `internal/agent/acp.go:147`, `internal/session/resume.go:237`
- Smell: After initialize, every `session/load` or `session/resume` failure is returned as `SESSION_GONE`, including `context.Canceled`. `resumeNeedsFreshStart` then calls `StartSession`. The issue requires that relabel for an RPC error. A cancelled request is not an RPC error. `spawnSession` does not look at the context, so the second process starts and initialize then returns the same cancellation. The native id is not replaced, because `StartSession` failed.
- Change: Not applied. Leaving `ctx.Err()` as itself would skip that second process. RPC failures must stay `SESSION_GONE` and still start once. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — Stop can pause a resume that is not in the map yet
- File: `internal/session/resume.go:161`, `internal/session/engine.go:542`
- Smell: A stored row is inserted into `e.sessions` only after the provider is running and the status write has set `running`. `Stop` does not take `beginSessionOp`. In that gap it misses the map and `stopStoredSession` writes `paused_resumable` without stopping the process. `Create` already has the same gap before it publishes the live session.
- Change: Not applied. Closing it needs one lock around Stop, Resume, and Handoff. Prior stop reviews left that lock as a plan item.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — folder containment is a second copy of the workspace check
- File: `internal/session/resume.go:225`, `internal/config/paths.go:83`
- Smell: `sessionFolderMissing` repeats the `filepath.Rel` escape check from `isWithinRoot`, then also treats a missing directory as the same error. It does not resolve symlinks. The three-line containment check is glue, not a second authz rule. The issue requires a missing directory, or a worktree path outside the project, to return 409 with the folder sentence. The HTTP test locks that sentence.
- Change: Not applied. Sharing the helper would not change the 409. Resolving symlinks would change which paths count as outside.
- Status: deferred

## Tests
Production files were not edited, so `go test ./internal/session/ ./internal/agent/ ./internal/server/` was not run.

## Follow-ups
- Git worktrees are created under `~/.roam/worktrees/<session id>`, which is outside the project path. Stored resume therefore returns the folder sentence for a normal git worktree after the process is gone. The issue output and `TestStoredResumeHTTPMissingOrOutsideFolderSaysStartNew` require that 409. Allowing the roam worktree root needs a plan, not a local edit.
- `ACPAdapter.StartSession` still does not send `InitialPrompt`. PTY writes it and OpenAI completes with it. A fresh ACP start keeps the checkpoint brief on the provider request only. Sending `session/prompt` from `StartSession` would also change `Create`. Leave that for a plan.
- Do not branch resume on agent id. Do not persist replayed `session/load` updates. Do not start a second process when spawn or initialize fails.
