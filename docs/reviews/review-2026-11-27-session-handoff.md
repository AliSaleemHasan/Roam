# Code elevation — session handoff and permission relay

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `internal/session/handoff.go`, `internal/session/permissions.go`, `internal/session/engine.go`, `internal/session/resume.go`, `internal/store/sessions.go`, `internal/store/store.go`, and their immediate interfaces (`store.Store` session/permission methods, `agent.AgentProvider`)

## Summary
Reviewed the handoff brief, provider switch, and permission relay against all 13 dimensions. The dominant risk was failure paths that looked finished: a permission decision was stored before the agent received it, and a failed handoff dropped the agent-row restore. No injection, secret, missing-authz, SSRF, or unbounded-list MUST-FIX. Session and permission writes still use the existing store, with no transaction held across a provider call. `engine.go` and `resume.go` lifecycle notes from `docs/reviews/review-2026-11-27-session-checkpoint.md` stay deferred and are not re-opened here.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [MUST-FIX] Error encapsulation — permission resolve recorded the decision before the agent got it
- File: `internal/session/permissions.go:55`
- Smell: `ResolvePermission` updated `permission_prompts` and then called `RespondPermission`. A failed reply, a closed engine, or a session that was no longer live left the row non-pending. The retry returned nil and did not reply. Two overlapping resolves could both pass the pending read, because `ResolvePermissionPrompt` updates by id with no pending guard, and both could deliver.
- Change: Reject a decision that is not allow or deny while the prompt is still pending. One in-flight call per permission id waits out its peer. Reply first. Record the decision only after the reply succeeds, on a context that is not cancelled by the caller. If that write fails, remember the decision that was already sent so a retry stores it and does not reply again.
- Status: applied (`938f93a`)

### [MUST-FIX] Error encapsulation — failed handoff dropped the agent restore and raced the provider
- File: `internal/session/handoff.go:242`
- Smell: After `Resume` failed, handoff wrote the previous native id onto whatever handle was current and ignored `UpdateSessionAgent`. The restore used the caller's context, so the same cancellation that failed resume also failed the restore. `ms.provider` was stored with no session lock while `Stop` and `Close` read it. Two overlapping handoffs could both pass the paused check and both start a run.
- Change: One session operation at a time for handoff and resume (re-entered when handoff calls resume). Swap the provider and clear the native id under the session lock. If resume did not install a new handle, restore that provider and native id, and return a failed agent-row restore with the resume error. If resume already started the replacement run, keep that provider and persist its native id instead of rolling it back. `Stop`, `Close`, `SendInput`, and resume read the provider under the same lock.
- Status: applied (`a20c93a`)

### [NICE-TO-HAVE] Performance and data access — completed steps are the oldest event page
- File: `internal/session/handoff.go:277`
- Smell: `completedSteps` calls `ListEventsAfter(sessionID, 0, 500)`. That read is indexed and capped, but it is the oldest 500 events of every kind. Chunk rows fill the page, so later assistant blocks never reach the brief. `ListEventsAfter` cannot express a descending or kind-filtered read. Paging in a loop would be the wrong fix.
- Change: Not applied. Add one store read for the recent `event.block` rows when that API exists.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a bad block payload is omitted from the brief
- File: `internal/session/handoff.go:287`
- Smell: `completedSteps` continues when a block payload does not unmarshal. The handoff still succeeds, and that step is missing with no error.
- Change: Not applied. One corrupt event should not fail the switch. Surfacing the skip needs a caller-visible partial result, which is a contract change.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a failed waiting transition leaves a pending prompt
- File: `internal/session/permissions.go:41`
- Smell: `HandlePermissionRequest` inserts the prompt, then moves the session to `waiting_permission`. If that transition fails, the row stays pending and a retry hits the primary key. There is no store delete for a prompt.
- Change: Not applied. The pending row is still the durable record the client can query. Undoing it needs a store method this path does not have.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./internal/session/` — passed after each production commit (`ok github.com/AliSaleemHasan/roam/internal/session`). The same package also passed with `-race`. No test files were edited.

## Follow-ups
- Add one store read for recent `event.block` events and use it from `completedSteps`. Do not page `ListEventsAfter` in a loop.
- No public API renames.
