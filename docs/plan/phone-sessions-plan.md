# Phone Session & Project Workspace Plan

## Problem Statement

After pairing a phone over Tailscale (or LAN), `web/src/pages/HomePage.tsx` renders static empty-state placeholders (`"No active sessions yet"` / `"No projects loaded yet"`) even though the Go backend already serves `/api/v1/capabilities`, `/api/v1/projects`, `/api/v1/sessions`, `/api/v1/sessions/{id}/input`, and `/ws`, and the UI components (`ProjectSwitcher`, `SessionList`, `SessionStream`, `VoiceInputBar`) already exist.

Additionally, three small contract gaps block end-to-end phone session creation:
1. `GET /api/v1/capabilities` does not include `workspace_roots`, so the phone UI cannot show allowed directories when creating a project.
2. `web/src/api/client.ts` lacks typed client helpers for `capabilities`, `listProjects`, `listSessions`, `createSession`, `getSession`, and `stopSession`, and `createProject` omits the required `path` field expected by `handlers_projects.go`.
3. `RoamWSClient` lacks a `disconnect()` method for clean React `useEffect` teardown when switching sessions.

## Tasks

| id | title | domain | deps |
|---|---|---|---|
| task-025 | Expose workspace_roots in /api/v1/capabilities | api | — |
| task-026 | Add typed workspace REST client helpers and RoamWSClient.disconnect() | ui | — |
| task-027 | Wire Projects and Sessions workspace UI into HomePage | ui | task-026 |
| task-028 | Rebuild embedded PWA and add phone session E2E verification | test | task-025, task-027 |

### task-025: Expose workspace_roots in /api/v1/capabilities
- **Domain**: `api`
- **Dependencies**: none
- **Scope**:
  - Include `workspace_roots: []string` (non-nil empty slice when none configured) in `GET /api/v1/capabilities` in `internal/server/handlers_projects.go`.
  - Add unit test verifying `workspace_roots` is returned alongside `agents`, `providers`, `skills`, and `forges`.

### task-026: Add typed workspace REST client helpers and RoamWSClient.disconnect()
- **Domain**: `ui`
- **Dependencies**: none
- **Scope**:
  - Add shared domain types in `web/src/types/workspace.ts` (`CapabilitiesResponse`, `ProjectRecord`, `SessionRecord`, `SessionDetailResponse`, `CreateSessionRequest`, etc.).
  - Add boundary-validated REST helpers in `web/src/api/client.ts`: `getCapabilities`, `listProjects`, `createProject` (supporting `path` + optional `root_id`), `listSessions`, `createSession`, `getSession`, `stopSession`.
  - Add `disconnect()` to `RoamWSClient` in `web/src/realtime/wsClient.ts` to close the socket and cancel pending reconnect timers cleanly.
  - Add Vitest unit tests covering boundary parsing and `RoamWSClient.disconnect()`.

### task-027: Wire Projects and Sessions workspace UI into HomePage
- **Domain**: `ui`
- **Dependencies**: `task-026`
- **Scope**:
  - Add `web/src/pages/useWorkspaceData.ts` hook to fetch/cache capabilities, projects, and sessions (with refresh on create/stop) without blocking spinners.
  - Wire `ProjectsPanel.tsx` into the `Projects` tab: list projects, display configured `workspace_roots`, and provide a "New project" form (`name`, `path`, optional `init_git`).
  - Wire `SessionsPanel.tsx` and `NewSessionForm.tsx` into the `Sessions` tab: switch projects with `ProjectSwitcher`, select or start a session (`project_id`, `agent_id`, `model_id`, `initial_prompt`), stream live events via `RoamWSClient` into `SessionStream`, send follow-up text/voice prompts with `VoiceInputBar`, and stop a running session.
  - Keep existing `SessionList` props backwards-compatible (optional `onSelectSession` callback).
  - Add Vitest component tests covering creating a project, starting a session, and viewing the active session stream + prompt composer.

### task-028: Rebuild embedded PWA and add phone session E2E verification
- **Domain**: `test`
- **Dependencies**: `task-025`, `task-027`
- **Scope**:
  - Rebuild `web/dist` -> `internal/webui/dist` -> `bin/roam` (`make build-pwa`).
  - Add E2E verification proving a paired phone client can load capabilities/projects, create a project, start a session, and open the active session view cleanly on mobile (`390x844`) and desktop (`1280x800`).
