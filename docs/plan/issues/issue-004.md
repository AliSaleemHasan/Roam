---
id: issue-004
title: Implement Store CRUD for projects, sessions, devices, and tokens
parent: issue-003
branch: issue/issue-003
deps: [issue-003]
source_tasks: [task-002]
domain: data
---

# issue-004: Implement Store CRUD for projects, sessions, devices, and tokens

## Intent
Implement the core persistence operations for owner metadata, projects (including path relocation), sessions with keyset pagination, paired devices, and atomic single-use pairing tokens.

## Inputs
- `issue-003` (`internal/store/sqlite.go`, `0001_init.sql`)

## Outputs
- `internal/store/projects.go`, `internal/store/sessions.go`, `internal/store/auth.go`

## Sub-tasks
1. Implement `daemon_meta` owner lock (`SetOwnerIfEmpty`, `GetOwner`) and `projects` CRUD (`Create`, `Get`, `List` with keyset cursor, `UpdatePath`).
2. Implement `sessions` CRUD (`Create`, `Get`, `UpdateStatus`, `List` filtered by `project_id`/`status` using keyset cursor `(updated_at, id)`).
3. Implement `pairing_tokens` (`Create`, atomic single-use `Consume`) and `devices` (`Create`, `GetByCookieHash`, `List`, `Revoke`).

## Acceptance criteria
- [ ] `Consume` burns a valid `pairing_token` atomically; a second call or expired token returns `ErrTokenInvalid`.
- [ ] `ListProjects` and `ListSessions` paginate deterministically via keyset cursor with no duplicates or skipped rows.
- [ ] Revoked or expired devices fail `GetByCookieHash`.
- [ ] Updating `projects.path` preserves all foreign-key linked sessions.

## Test strategy
Unit tests in `internal/store/` covering concurrent token consumption, cursor pagination, device revocation, and project path relocation.
