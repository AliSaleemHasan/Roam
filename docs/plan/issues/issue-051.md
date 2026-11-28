---
id: issue-051
title: Add typed workspace REST client helpers and RoamWSClient.disconnect()
parent: null
branch: issue/issue-051
deps: []
source_tasks: [task-026]
domain: ui
---

# issue-051: Add typed workspace REST client helpers and RoamWSClient.disconnect()

## Intent

`web/src/api/client.ts` currently only exposes `pairDevice`, `getMe`, and `createProject` (and `CreateProjectRequest` omits `path`, which the backend requires). `web/src/realtime/wsClient.ts` also has no `disconnect()` method for clean React `useEffect` teardown.

Add strict boundary-validated REST client helpers for capabilities, projects, and sessions, and add `RoamWSClient.disconnect()`.

## Inputs

- `docs/plan/phone-sessions-plan.md`
- `internal/server/handlers_projects.go`
- `internal/server/handlers_sessions.go`
- `web/src/api/client.ts`
- `web/src/realtime/wsClient.ts`

## Deliverables

- Create `web/src/types/workspace.ts` with strict domain types for `CapabilitiesResponse` (`agents`, `providers`, `workspace_roots`), `ProjectRecord`, `SessionRecord`, `CreateSessionRequest`, `SessionDetailResponse`, and `StopSessionResponse`.
- Extend `web/src/api/client.ts` with `getCapabilities()`, `listProjects()`, `createProject()` (accepting optional `path` and `root_id` while staying backwards-compatible with existing `client.test.ts`), `listSessions(projectId?)`, `createSession()`, `getSession(id)`, and `stopSession(id)`.
- Add `disconnect()` to `RoamWSClient` in `web/src/realtime/wsClient.ts` that closes the active WebSocket (preventing reconnect) and clears any pending reconnect timer.
- Add a new Vitest test file covering the new client parsers and `RoamWSClient.disconnect()`.

## Acceptance Criteria

- [ ] `getCapabilities()`, `listProjects()`, `listSessions()`, `createSession()`, `getSession()`, and `stopSession()` validate responses cleanly against Go's JSON shapes.
- [ ] `createProject()` sends `path` when provided while preserving backwards compatibility with existing `client.test.ts`.
- [ ] `RoamWSClient.disconnect()` closes the socket and prevents scheduled reconnect attempts.
- [ ] `npm --prefix web run typecheck && npm --prefix web test -- --run` passes.
