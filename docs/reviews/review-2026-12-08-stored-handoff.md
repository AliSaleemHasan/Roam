# Code elevation — stored session handoff

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `internal/session/handoff.go`, `internal/session/resume.go` (`ef44ff55948a3503233b851c400ffbeb4afd7f7a..HEAD`)

## Summary
Reviewed the stored-handoff diff against all 13 dimensions. A row that is not in the engine map is attached as `paused_resumable`, the existing brief is compiled, and `resume` is called with `startNew` so the target `StartSession` does not load the previous native id from the row, the handle, or the checkpoint. `Resume` still passes `startNew` false and keeps that restore. A live `running` session still fails `requirePausedHandoff` before any provider call. An unknown target agent returns `agentNotConnectedError`, which unwraps to `ErrProviderNotFound`, so the HTTP status stays 400 and the detail is the connect sentence. The attach path still rejects a missing or outside work directory. Pairing auth on `POST /sessions/{id}/handoff` is unchanged. No new query loop and no transaction held across agent IO.

The dominant risk is attaching through the previous provider, and publishing the map entry before the target process exists. Neither one breaks the paused, completed, live-running, unknown-id, or unknown-target proofs. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Dependency inversion — stored handoff still requires the previous agent
- File: `internal/session/handoff.go:195`, `internal/session/resume.go:197`
- Smell: The target provider is resolved first. A missing map entry then goes through `attachStoredSession`, which returns the connect error when `sess.AgentID` is not in the catalog. `startNew` never calls that provider. The 400 names the previous agent, and the target does not start.
- Change: Not applied. Building the paused row without the previous provider would be a new success path. `Resume` still needs that provider to reload the native session.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — the map entry is published before the target starts
- File: `internal/session/handoff.go:183`, `internal/session/handoff.go:211`
- Smell: The attached row is inserted so `resume` sees the swapped provider instead of attaching a second session on the previous agent. `Stop` does not take `beginSessionOp`. In that window the state is `paused_resumable`, so `Stop` returns nil and the start still proceeds. `Subscribe` can hold a channel. On a later start failure the cleanup deletes the map entry and does not close those channels. `SendInput` sees the map entry and returns invalid transition instead of the stored continue path.
- Change: Not applied. Closing the window needs one lock around Stop, Subscribe, SendInput, and Handoff. The resume review left that lock as a plan item. Closing subscriber channels only in this defer would be new failure-path behavior.
- Status: deferred

## Tests
Production files were not edited, so `go test ./internal/session/ ./internal/server/ -count=1 -timeout 180s` was not run.

## Follow-ups
- `managedSession.initialPrompt` is set only in `Create` and is not a column on the stored row. A stored handoff brief therefore has an empty Goal section. The checkpoint failure reason, completed steps, and note are still included. Persisting the original prompt needs a plan.
- Do not load the previous native id on this path, and do not start the previous provider to "fix" the attach check.
