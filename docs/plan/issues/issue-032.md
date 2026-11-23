---
id: issue-032
title: Add native permission prompt cards and Resume/Handoff modal UI
parent: issue-031
branch: issue/issue-031
deps: [issue-031]
source_tasks: [task-014]
domain: ui
---

# issue-032: Add native permission prompt cards and Resume/Handoff modal UI

## Intent
Expose the two highest-value mobile control surfaces: 1-tap `Allow / Deny` cards for live native agent permission requests, and the `Resume` / `Switch Model (Handoff)` flow when a session pauses on a token limit or error.

## Inputs
- `issue-031` (`web/src/components/SessionStream.tsx`)

## Outputs
- `web/src/components/PermissionCard.tsx`, `web/src/components/HandoffModal.tsx`

## Sub-tasks
1. Build `PermissionCard` displaying pending native agent requests (`tool_name`, detail payload) with accessible 1-tap `Allow` and `Deny` buttons disabled while in-flight to prevent double submission.
2. Build `PausedBanner` and `HandoffModal` shown whenever a session enters `paused_resumable`, offering 1-tap **Resume (Same Model)** (`POST /resume`) or **Switch Model** (`POST /handoff` picking any discovered agent/model + optional note).
3. Add a `Stop` button on running sessions calling `POST /sessions/:id/stop`.

## Acceptance criteria
- [ ] Clicking `Allow` or `Deny` posts to `/permission/:perm_id` (or sends `permission.reply`) and locks buttons cleanly until resolved.
- [ ] When a session status becomes `paused_resumable`, both `Resume` and `Switch Model` controls appear immediately with checkpoint summary context.
- [ ] Submitting `HandoffModal` calls `POST /api/v1/sessions/:id/handoff` and updates active agent/model badges.

## Test strategy
Vitest + Testing Library tests in `PermissionCard.test.tsx` and `HandoffModal.test.tsx` verifying loading, error, and idempotent click states.
