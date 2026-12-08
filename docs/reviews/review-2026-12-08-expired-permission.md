# Code elevation — expired detached permission

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `internal/session/permissions.go`, `internal/server/handlers_projects.go` (`40e2c2411ba083c42ec5ad31c11b0a79817e6885..HEAD`)

## Summary
Reviewed the expired-permission diff against all 13 dimensions. A pending prompt whose session row exists, and whose id is not in the engine map, is stored as `expired`. `ResolvePermission` returns `ErrPermissionExpired`, and `classifyAPIError` maps that sentinel to 409 `CONFLICT`. The detail is the sentence on the sentinel. `RespondPermission` is not called. The prompt is loaded and checked for this session and for `pending` before that branch, including again under the per-id leader. A second resolve sees a non-pending status and returns without a provider call. A live map entry still uses `respondLivePermission`, which delivers allow or deny once. An unknown id with no prompt still returns `store: not found` from the prompt read, before the session lookup. Unsupported decisions are rejected before either branch. The route is still `POST /api/v1/sessions/{id}/permission/{perm_id}` behind the device cookie and origin check. The status value is a constant passed as a bound parameter. No new query loop and no transaction held across agent IO.

The dominant risk is a resume publishing the map entry after the live check and before the expire write. That window does not call the provider, which is what this issue requires for a process the engine was not holding. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Cyclomatic complexity — expire does not hold the session op
- File: `internal/session/permissions.go:123`, `internal/session/resume.go:174`
- Smell: `ResolvePermission` reads the map and then, when the id is absent, writes `expired`. It does not take `beginSessionOp`. `Resume` can insert the map entry in between. The expire write still skips `RespondPermission`. The old prompt is not a decision for the process `Resume` just started.
- Change: Not applied. Taking the op lock would make an overlapping resume or send return 409. That is a new overlap rule. Delivering the stored decision on that path would call the provider, which this issue forbids when the map did not hold the row.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — the expire write uses the request context
- File: `internal/session/permissions.go:166`
- Smell: The live path persists with `context.WithoutCancel` only after the provider accepts. `expireDetachedPermission` reads the session and updates the prompt on the request context. A canceled request can return `context canceled` instead of `ErrPermissionExpired`, and the prompt can stay `pending`. The error is returned, not discarded. The prompt read above this branch already uses that same context.
- Change: Not applied. Detaching the update would expire the prompt after the client is gone. That is a different cancel outcome, and the reads in `ResolvePermission` would still fail closed on cancel.
- Status: deferred

## Tests
Production files were not edited, so `go test ./internal/session/ ./internal/server/ -count=1 -timeout 180s` was not run.

## Follow-ups
- Do not move the session row off `waiting_permission` in this gate. The issue only changes the prompt status. Send and stop already handle a stored row this process is not holding.
- Do not call the provider to answer the old card.
- `permission.reply` still ignores the engine error. `PermissionCard` posts the HTTP route, which returns the sentence. Do not add a websocket problem frame here.
