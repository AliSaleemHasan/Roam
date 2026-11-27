---
id: issue-027
title: Implement project, session, and handoff REST handlers with LRU cache
parent: issue-026
branch: issue/issue-026
deps: [issue-025, issue-026]
source_tasks: [task-012]
domain: api
---

# issue-027: Implement project, session, and handoff REST handlers with LRU cache

## Intent
Implement all `/api/v1/*` JSON/multipart handlers for capabilities, projects (including lazy diff and path updates), sessions, input, resume, handoff, permission reply, and stop—backed by a 15s LRU + `singleflight` read cache.

## Inputs
- `issue-026` (`internal/server/router.go`)

## Outputs
- `internal/server/handlers_projects.go`, `internal/server/handlers_sessions.go`, `internal/server/cache.go`

## Sub-tasks
1. Implement `GET /api/v1/capabilities`, `GET/POST /api/v1/projects` (enforcing `ValidateWorkspacePath`), `PATCH /api/v1/projects/:id`, and `GET /api/v1/projects/:id/diff?stat=1|file=<path>`.
2. Implement `GET/POST /api/v1/sessions`, `GET /api/v1/sessions/:id`, `POST /input` (JSON text or <= 15 MB multipart audio), `POST /resume`, `POST /handoff`, `POST /permission/:perm_id`, and `POST /stop`.
3. Add a 15s TTL LRU + `golang.org/x/sync/singleflight` cache for read-heavy git/forge status & diff queries with instant invalidation on writes.

## Acceptance criteria
- [ ] All endpoints match `docs/plan/plan.md` §6 request/response shapes and status codes (`200`/`201`/`202`).
- [ ] Concurrent identical `diff?stat=1` requests coalesce via `singleflight` into a single `git` invocation and invalidate after a write.
- [ ] `POST /api/v1/projects` rejects paths escaping `workspace_roots` with `403` RFC 9457 problem JSON.

## Test strategy
`httptest` handler tests in `internal/server/handlers_test.go` verifying every route, cursor pagination, `singleflight` coalescing, and validation errors.
