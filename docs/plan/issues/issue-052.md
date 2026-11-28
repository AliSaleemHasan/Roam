---
id: issue-052
title: Wire Projects and Sessions workspace UI into HomePage
parent: null
branch: issue/issue-052
deps: [issue-051]
source_tasks: [task-027]
domain: ui
---

# issue-052: Wire Projects and Sessions workspace UI into HomePage

## Intent

Replace the static placeholders in `web/src/pages/HomePage.tsx` with working mobile-first Projects and Sessions views so a user paired from their phone can add a project, start a coding-agent session, stream live output, send text or voice follow-up prompts, and stop a session.

## Inputs

- `docs/plan/phone-sessions-plan.md`
- `web/src/pages/HomePage.tsx`
- `web/src/api/client.ts`
- `web/src/types/workspace.ts`
- `web/src/realtime/wsClient.ts`
- `web/src/components/ProjectSwitcher.tsx`
- `web/src/components/SessionList.tsx`
- `web/src/components/SessionStream.tsx`
- `web/src/components/VoiceInputBar.tsx`

## Deliverables

- Add `web/src/pages/useWorkspaceData.ts` to load capabilities, projects, and sessions with simple in-memory caching and mutation refresh helpers (`addProject`, `startSession`, `endSession`).
- Add `web/src/pages/ProjectsPanel.tsx`: displays configured projects, shows `workspace_roots` hints, and provides an accessible "New project" form (`name`, `path`, optional `init_git`) calling `createProject`.
- Add `web/src/pages/NewSessionForm.tsx`: lets the user pick a project, agent/provider, model, and initial prompt and start a session via `createSession`.
- Add `web/src/pages/SessionsPanel.tsx`: renders `SessionList` (extending `SessionListProps` with an optional `onSelectSession?: (sessionId: string) => void` callback while preserving existing behavior), `NewSessionForm`, and the active session workspace (`RoamWSClient` live stream into `SessionStream`, `VoiceInputBar` for text/voice prompts, and a `Stop` action).
- Update `web/src/pages/HomePage.tsx` to render `ProjectsPanel` for `section === "projects"` and `SessionsPanel` for `section === "sessions"` while keeping `section === "device"` intact.
- Add a new Vitest test file verifying creating a project, starting a session from the UI, and rendering the active session stream + prompt composer.

## Acceptance Criteria

- [ ] On the `Projects` tab, users see existing projects (or a clear empty state with configured `workspace_roots`) and can create a project via the form.
- [ ] On the `Sessions` tab, users can start a new session by choosing project, agent/provider, model, and prompt, and immediately see the active session stream + `VoiceInputBar`.
- [ ] Switching away from or unmounting an active session calls `RoamWSClient.disconnect()`.
- [ ] All controls meet WCAG 2.2 accessibility standards (explicit labels, `min-h-11` targets, semantic theme tokens, zero raw color literals).
- [ ] `npm --prefix web run typecheck && npm --prefix web test -- --run && npm --prefix web run build` passes.
