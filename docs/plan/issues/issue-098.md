---
id: issue-098
title: Stop a session without a checkpoint
parent: null
branch: issue/issue-098
deps: []
source_tasks: [task-001]
domain: api
---

# issue-098: Stop a session without a checkpoint

## Intent

`POST /api/v1/sessions/{id}/stop` returns the raw engine or store error when no checkpoint exists, so the phone never stores `paused_resumable` and Stop looks like it did nothing. A completed pause returns 200 even when `checkpoint_id` is empty. A process that cannot be paused returns one short sentence.

## Inputs

- `postSessionStop` in `internal/server/handlers_sessions.go` and `latestCheckpointID`, which already treats `store.ErrNotFound` as an empty id.
- `SessionEngine.Stop` in `internal/session/engine.go`. `TestStopFlushesCheckpointBeforeExit` still wants a checkpoint when the repo has a git HEAD.
- `parseStopSessionResponse` in `web/src/api/client.ts`. `readRequiredString` rejects an empty string, so an empty `checkpoint_id` currently throws and `endSession` leaves the status unchanged.
- `endSession` in `web/src/pages/useWorkspaceData.ts`.

## Outputs

- Success `200`: `session_id`, `status`, `checkpoint_id`. `checkpoint_id` may be `""`. Status is `paused_resumable` when this call paused a `running` or `waiting_permission` session, including a row whose process is no longer in memory.
- An engine error after the stored status is already `paused_resumable` is still 200.
- An already `paused_resumable`, `completed`, or `failed` session returns 200 with that status and does not call the provider.
- Failure problem+json detail is exactly `Could not stop this session.` Unknown id stays the existing not-found problem.
- The stop parser accepts an empty `checkpoint_id` and no other field gets a looser reader.

## Sub-tasks

1. Return 200 from stop when the session is paused or already terminal, with an empty checkpoint id when none is stored, and persist `paused_resumable` when the process is already gone.
2. Write the short problem only when the process did not pause. Keep `TestStopFlushesCheckpointBeforeExit` green.
3. Accept an empty `checkpoint_id` in `parseStopSessionResponse` so `endSession` can store the returned status.

## Acceptance criteria

- [ ] A running session with no checkpoint row returns 200, `status` `paused_resumable`, and `checkpoint_id` `""`. Evidence: a new server test.
- [ ] A provider that does not pause returns problem+json whose detail is `Could not stop this session.` and the detail does not contain the raw Go error. Evidence: the same server test.
- [ ] A 200 body with an empty `checkpoint_id` parses, and `endSession` sets that session's status from the body. Evidence: a client or workspace Vitest.
- [ ] `TestStopFlushesCheckpointBeforeExit` still passes, and `cmd/roam/up_lan_test.go` and `cmd/roam/startup_ux_test.go` are untouched.

## Test strategy

Add the server test next to the existing session handler tests and run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/session-stop/go-test.txt" -- -count=1 ./internal/server/... ./internal/session/...`. Run the stop parser Vitest from `web/` with `web/node_modules` vitest. The connected check is `endSession`: success updates the matching session, and a thrown stop leaves the previous status. Proof is the test output under `$ROAM_VERIFY_EVIDENCE`.
