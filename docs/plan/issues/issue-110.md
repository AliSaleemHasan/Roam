---
id: issue-110
title: Make the menu a full page
parent: null
branch: issue/issue-110
deps: [issue-109]
source_tasks: [task-001]
domain: ui
---

# issue-110: Make the menu a full page

## Intent

The sessions menu is a left drawer about 20rem wide. It should cover the whole viewport on a phone and on a wide window, and a tap on that surface should leave it open.

## Inputs

- `web/src/pages/sessions-menu.css` sets the dialog to `min(20rem, calc(100dvw - 1.5rem))` and a right border.
- `SessionsMenu` opens a native dialog named Sessions with `showModal()`, `closedby="any"`, and a click on the dialog box calls dismiss.
- Projects, Device, the session list, Connect / Scan, and the session actions already render inside that dialog.

## Outputs

- The dialog width and height are the viewport (`100dvw` and `100dvh`) at every width. The drawer gap and the right edge border are gone.
- Close, Escape, and choosing a destination still dismiss it. A click on the menu surface does not.
- The open-session composer and the pair page are unchanged.

## Sub-tasks

1. Size the dialog to the viewport and drop the drawer edge.
2. Dismiss only from Close, Escape, or the back gesture.
3. Lock the size and the surface click in the menu test.

## Acceptance criteria

- [ ] The Sessions dialog stylesheet sizes it to the viewport width and height. Evidence: `SessionsPanel.menu.test.tsx` reads `sessions-menu.css`.
- [ ] Close still dismisses the dialog, and a click on the menu surface does not. Evidence: the same test.
- [ ] Projects, Device, and Sessions are still buttons inside that dialog. Evidence: `App.shell.test.tsx`.
- [ ] Diff and Stop stay inside the dialog, and the pair page has no Menu. Evidence: `SessionsPanel.actions.test.tsx` and the pair assertion in `App.closed.test.tsx`.

## Test strategy

Run `npm test -- src/pages/SessionsPanel.menu.test.tsx src/App.shell.test.tsx src/pages/SessionsPanel.actions.test.tsx src/App.closed.test.tsx` in `web/`. The phone screenshot of the full-bleed menu is part of the UI run on issue-113. Proof for this issue is the Vitest output.
