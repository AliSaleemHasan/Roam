---
id: issue-128
title: Move Diff and Stop onto the open session
parent: null
branch: issue/issue-128
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-128: Move Diff and Stop onto the open session

## Intent

Diff and Stop leave the sessions dialog and sit on the open conversation, with the same git and status rules, so the menu can become a list.

## Inputs

- `web/src/pages/SessionsPanel.tsx` session catalog, where Diff, Stop, and `DiffDrawer` are mounted.
- `web/src/pages/SessionsPanel.controls.test.tsx` and `web/src/pages/SessionsPanel.actions.test.tsx`.

## Outputs

- Diff and Stop render in the open-conversation column, above the transcript.
- The sessions dialog no longer contains a button named Diff or Stop.

## Sub-tasks

1. Render the existing Diff and Stop buttons in the conversation column. Diff stays limited to a git project. Stop stays limited to a stoppable status and keeps its busy label.
2. Unmount that pair from the dialog body. Keep `DiffDrawer` as the diff surface.
3. Point the control and action tests at the conversation column, and lock that the dialog does not contain those names.

## Acceptance criteria

- [ ] With a git session open, Diff is outside the sessions dialog and still reveals the diff. Evidence: `npm test -- src/pages/SessionsPanel.controls.test.tsx` in `web/`.
- [ ] With a stoppable session, Stop is outside the dialog and still calls end. Evidence: `npm test -- src/pages/SessionsPanel.actions.test.tsx` in `web/`.
- [ ] Delete still asks first, and the composer still sends. Evidence: `npm test -- src/pages/SessionsPanel.delete.test.tsx src/pages/SessionsPanel.composer.test.tsx` in `web/`.

## Test strategy

Run the three commands above from `web/`. Inputs are the existing session fixtures in those tests. Proof is the Vitest pass. The phone PNG set waits for issue-131.
