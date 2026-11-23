---
id: issue-005
title: Implement Store event replay, checkpoints, idempotency, and pruning
parent: issue-003
branch: issue/issue-003
deps: [issue-004]
source_tasks: [task-002]
domain: data
---

# issue-005: Implement Store event replay, checkpoints, idempotency, and pruning

## Intent
Implement high-throughput batched event appends, `after=<last_event_id>` cursor replay, checkpoint/permission persistence, `idempotency_keys`, `audit_log`, and size/retention pruning.

## Inputs
- `issue-004` (`internal/store/sessions.go`)

## Outputs
- `internal/store/events.go`, `internal/store/checkpoints.go`, `internal/store/retention.go`

## Sub-tasks
1. Implement batched `AppendEvents` (enforcing 256 KB payload cap with truncation marker) and indexed `ListEventsAfter(sessionID, afterID, limit)`.
2. Implement `SaveCheckpoint` (enforcing 2 MB diff cap and retaining last 50 per session), `LatestCheckpoint`, `permission_prompts` CRUD, and `audit_log` append.
3. Implement `idempotency_keys` (`Get`, `Put`) and hourly pruning helper removing expired tokens/keys.

## Acceptance criteria
- [ ] `ListEventsAfter` returns strictly ascending events `> afterID` using `UX_events_session_id`.
- [ ] Oversize event payloads (> 256 KB) and diff patches (> 2 MB) are safely truncated with explicit markers.
- [ ] Saving > 50 checkpoints for one session prunes the oldest rows beyond 50.
- [ ] Pruning deletes expired `pairing_tokens` and `idempotency_keys` while keeping active rows intact.

## Test strategy
Unit tests in `internal/store/` covering batch insert, cursor replay, payload/diff caps, 50-checkpoint retention, and expiry cleanup.
