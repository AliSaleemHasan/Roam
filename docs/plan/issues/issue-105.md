---
id: issue-105
title: Hide the tab bar inside an open session
parent: null
branch: issue/issue-105
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-105: Hide the tab bar inside an open session

## Intent

An open session should not sit above the Sessions, Projects, and Device tabs. The menu button becomes a small icon named Menu, and the menu gains Projects and Device so those pages stay reachable while the tabs are hidden.

## Inputs

- `web/src/App.tsx` renders the Primary nav on every paired page.
- `web/src/pages/HomePage.tsx` already knows when a conversation is open.
- `web/src/pages/SessionsMenu.tsx` is the dialog. It opens from a bordered button named Sessions.

## Outputs

- While a session is open, the document has no navigation named Primary.
- The trigger is a button named Menu. It has no resting border, its icon is `aria-hidden`, and the hit target stays at least 44px. Keyboard focus still draws the existing ring.
- The open dialog lists Projects and Device. Choosing one closes the dialog and shows that section. The tabs return on those sections until issue-109.
- The pair page and the checking state do not gain a Menu button.

## Sub-tasks

1. Lift the open-conversation flag to the shell and skip the Primary nav while it is set.
2. Replace the Sessions label with an icon button named Menu, and add Projects and Device rows to the dialog.
3. Cover the open session, the two new rows, and the pair page in Vitest.

## Acceptance criteria

- [ ] An open session has no navigation named Primary, and it has a button named Menu. Evidence: a Sessions panel Vitest.
- [ ] Menu has no border class, and the dialog contains buttons named Projects and Device that switch sections. Evidence: the same test.
- [ ] The pair page has no button named Menu. Evidence: the existing App shell pair test.
- [ ] Session select, the new-session form, and Delete session still live in the dialog. Evidence: the existing menu tests still pass.

## Test strategy

Run `npm test -- src/App.shell.test.tsx src/pages/SessionsPanel.controls.test.tsx` in `web/`. Then read the menu button and dialog against `.agents/skills/web-design-guidelines/references/command.md`: accessible name, focus ring, and `overscroll-behavior: contain` on the dialog. Proof is the Vitest output.
