---
id: issue-088
title: Mount PermissionCard, HandoffModal, and DiffDrawer in SessionsPanel
parent: null
branch: issue/issue-088
deps: [issue-083]
source_tasks: [task-005]
domain: ui
---

# issue-088: Mount PermissionCard, HandoffModal, and DiffDrawer in SessionsPanel

## Intent

`PermissionCard`, `HandoffModal`, and `DiffDrawer` were built and unit-tested in isolation but never mounted in `SessionsPanel`, leaving users unable to approve/deny agent permission prompts, resume or hand off paused sessions to another agent/model, or inspect git diffs from the active session. Wire all three into `SessionsPanel`.

## Inputs

- `web/src/pages/SessionsPanel.tsx`
- `web/src/components/PermissionCard.tsx`
- `web/src/components/HandoffModal.tsx`
- `web/src/components/DiffDrawer.tsx`
- `web/src/api/client.ts`

## Outputs

- `SessionsPanel` renders pending permissions (from both live `event.permission` WS frames and `GET /api/v1/sessions/{id}` on selection) using `PermissionCard`, wired to `POST /api/v1/sessions/{id}/permission/{perm_id}` and removing resolved prompts.
- `SessionsPanel` mounts `HandoffModal` (Resume button for paused sessions + Handoff modal to switch to any discovered agent/model) and refreshes sessions on success.
- `SessionsPanel` provides a **Diff** toggle mounting `DiffDrawer` for the active session's project.

## Sub-tasks

1. Fetch active session details (`GET /api/v1/sessions/{id}`) on selection and merge live `event.permission` frames to render `PermissionCard` with Allow/Deny wired to `POST /api/v1/sessions/{id}/permission/{perm_id}`.
2. Mount `HandoffModal` (passing discovered agents/models from `capabilities`) and a toggleable `DiffDrawer` (for the active session's `project_id`) in `SessionsPanel.tsx`.
3. Add Vitest tests verifying permission approval/denial, Resume/Handoff modal actions, and Diff drawer toggle in `SessionsPanel`.

## Acceptance criteria

- [ ] When an `event.permission` frame arrives (or a session has pending permissions), `PermissionCard` renders inline and clicking Allow/Deny calls `POST /api/v1/sessions/{id}/permission/{perm_id}` and dismisses the card.
- [ ] Paused sessions expose Resume and Handoff controls via `HandoffModal` populated with real discovered agents/models from `capabilities` (connected feature: `SessionList` and `NewSessionForm` capabilities).
- [ ] Active sessions provide a **Diff** button that opens `DiffDrawer` for the session's project.
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.

## Test strategy

Add Vitest tests in `web/src/pages/` exercising `PermissionCard`, `HandoffModal`, and `DiffDrawer` inside `SessionsPanel`, and run `npm --prefix web test` and `npm --prefix web run build`.
