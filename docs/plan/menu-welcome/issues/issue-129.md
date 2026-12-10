---
id: issue-129
title: Shape the menu as Welcome and open sessions
parent: null
branch: issue/issue-129
deps: [issue-128]
source_tasks: [task-002]
domain: ui
---

# issue-129: Shape the menu as Welcome and open sessions

## Intent

The menu opens as one full-page surface: Welcome, the sessions already loaded, and three pinned text keys. Fields and the project switcher leave this surface.

## Inputs

- `web/src/pages/SessionsMenu.tsx`, `web/src/pages/sessions-menu.css`, and `web/src/pages/SessionsPanel.tsx`.
- The session page from `GET /api/v1/sessions` already held by `useSessionList`.
- `web/src/pages/SessionsMenu.fullpage.test.tsx`, `web/src/pages/SessionsPanel.menu.test.tsx`, `web/src/App.closed.test.tsx`, `web/src/App.shell.test.tsx`, and `web/src/App.resume.test.tsx`.

## Outputs

- Dialog heading Welcome. Close stays.
- One row per loaded session, in the existing list order, with the title, status, and project name as text. No `ProjectSwitcher` in the dialog.
- A footer pinned to the bottom safe area with Create or update session, Create project, and Device. No Settings key.
- The dialog contains no text field, no new-session form, no Connect / Scan, and no Switch Model.

## Sub-tasks

1. Lay the dialog out as a column: header, scrolling list, pinned footer. Keep the viewport size, Close, Escape, and the reduced-motion transition.
2. Render every loaded session as a row. A row calls the existing open-session path and closes the dialog. An empty list shows the line "No open sessions". A failed list shows the existing alert.
3. Update the menu, shell, and resume tests for Welcome, the rows, and the three keys.

## Acceptance criteria

- [ ] The open dialog's heading is Welcome, and its bottom keys are Create or update session, Create project, and Device. Evidence: `npm test -- src/pages/SessionsMenu.fullpage.test.tsx src/App.shell.test.tsx` in `web/`.
- [ ] The dialog lists the loaded sessions, a row opens that session and closes the dialog, and the dialog has no text field and no project switcher. Evidence: `npm test -- src/pages/SessionsPanel.menu.test.tsx src/App.closed.test.tsx` in `web/`.
- [ ] The pair page has no Menu, and an empty Sessions page still offers New session outside the dialog. Evidence: `npm test -- src/App.closed.test.tsx src/App.resume.test.tsx` in `web/`.

## Test strategy

Run the commands in the acceptance criteria from `web/`. Inputs are the fixtures those tests already mount. Proof is the Vitest pass. Keys may be present before issue-130 and issue-131 wire their destinations. The phone PNG set waits for issue-131.
