---
id: issue-099
title: Delete a session and keep the project
parent: issue-098
branch: issue/issue-098
deps: [issue-098]
source_tasks: [task-002]
domain: api
---

# issue-099: Delete a session and keep the project

## Intent

The phone cannot delete a session. Add `DELETE /api/v1/sessions/{id}` that removes the session row and a roam-managed worktree, and leaves the project folder on disk.

## Inputs

- Stop from issue-098. A live `running` or `waiting_permission` session is stopped before the row is removed. If that stop cannot pause it, delete returns the same short problem and leaves the row.
- `sessions`, `events`, `checkpoints`, and `permission_prompts` in `internal/store/migrations/0001_init.sql`. The child tables use `ON DELETE CASCADE`. There is no `DeleteSession` store method today.
- `removeWorktree` in `internal/session/engine.go`. It removes the session worktree, not `projects.path`.

## Outputs

- `DELETE /api/v1/sessions/{id}` returns `204` and an empty body when the row is deleted and when the row is already gone.
- The project row and `projects.path` remain. Events, checkpoints, and permission prompts for that session are gone with the cascade.
- A roam worktree for that session is removed. A session that did not use a worktree does not call `removeWorktree`.
- No schema migration.

## Sub-tasks

1. Add `DeleteSession` that deletes one session by primary key and relies on the existing cascade.
2. Add the route: stop a live session, remove a roam worktree only when that session had one, then delete the row.
3. Add a Go test that a second DELETE is 204 and that the project path is still present.

## Acceptance criteria

- [ ] DELETE of a paused session returns 204, the session row is gone, and the project row and its path remain. Evidence: a store or server test that stats the project directory.
- [ ] DELETE of an unknown id returns 204. Evidence: the same test.
- [ ] DELETE of a `running` session that cannot be paused returns the stop problem and the session row remains. Evidence: the server test with a provider that refuses to stop.
- [ ] A session created with a worktree loses that worktree, and a session without one does not remove the project directory. Evidence: the engine test.

## Test strategy

Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/session-delete/go-test.txt" -- -count=1 ./internal/store/... ./internal/session/... ./internal/server/...`. Connected checks are the project CRUD test (`TestProjectCRUDAndPathRelocationPreservesSessions` still passes) and issue-098's stop success. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`.
