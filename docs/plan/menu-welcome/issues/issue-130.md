---
id: issue-130
title: Open create or update session in a modal
parent: null
branch: issue/issue-130
deps: [issue-129]
source_tasks: [task-003]
domain: ui
---

# issue-130: Open create or update session in a modal

## Intent

Create or update session closes the menu and opens one dialog that holds the existing new-session form. A paused session also offers Switch Model there. Connect / Scan moves into that dialog.

## Inputs

- `NewSessionForm`, `PausedSessionHandoff` / `HandoffModal`, and `ConnectProviderCard`.
- `web/src/pages/SessionsPanel.dialog.test.tsx`, `web/src/pages/SessionsPanel.connect.test.tsx`, and `web/src/pages/NewSessionForm.test.tsx`.

## Outputs

- A dialog named Create or update session, opened only from that menu key, after the menu closes.
- The dialog contains the existing new-session fields and posts `POST /api/v1/sessions`. Success opens the created session.
- When the open session is `paused_resumable` and a checkpoint summary exists, the dialog shows the existing Switch Model button. That button still opens the handoff dialog.
- Connect / Scan uses its current show and hide rule inside this dialog. The menu does not contain it.

## Sub-tasks

1. Add the dialog and open it from the menu key. Escape and a close control dismiss it and leave the menu closed.
2. Mount `NewSessionForm` in it. Mount Switch Model only for a paused session that already has a checkpoint summary.
3. Move Connect / Scan into this dialog and retarget the connect and dialog tests.

## Acceptance criteria

- [ ] The menu key closes the menu and shows the new-session fields in the create dialog. A successful create opens that session. Evidence: `npm test -- src/pages/SessionsPanel.dialog.test.tsx src/pages/NewSessionForm.test.tsx` in `web/`.
- [ ] A paused session with a checkpoint shows Switch Model in that dialog, and the handoff still updates the session. Evidence: `npm test -- src/pages/SessionsPanel.dialog.test.tsx` in `web/`.
- [ ] Connect / Scan is inside the create dialog and absent from the menu. Evidence: `npm test -- src/pages/SessionsPanel.connect.test.tsx` in `web/`.

## Test strategy

Run the commands above from `web/`. Inputs are the existing workspace fixtures. Proof is the Vitest pass. The phone PNG set waits for issue-131.
