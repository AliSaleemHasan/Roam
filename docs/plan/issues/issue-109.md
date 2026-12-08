---
id: issue-109
title: Make the menu the only navigation
parent: issue-105
branch: issue/issue-105
deps: [issue-108]
source_tasks: [task-005]
domain: ui
---

# issue-109: Make the menu the only navigation

## Intent

Projects and Device are in the menu, and the session list is in the menu. The tab bar and the on-page session catalog repeat them. One navigation remains.

## Inputs

- Issue-105 hid the Primary nav only while a session is open, and added Projects and Device to the dialog.
- `HomePage` still renders a Sessions heading, the new-session form, and the session list when no conversation is open.
- `App.shell.test.tsx` locks the Primary nav and the three tab buttons.

## Outputs

- A paired page has no navigation named Primary, on the session, on Projects, and on Device.
- With no session open, the page shows the Menu button and the sentence "Open the menu to start or continue a session." It does not show the new-session form or the session list.
- Choosing Projects or Device from the menu still renders those panels. The skip link stays.
- The pair page is unchanged: no Menu button, no tabs.

## Sub-tasks

1. Remove the Primary nav from the paired shell.
2. Replace the closed sessions catalog with the one sentence, and keep Projects and Device as menu destinations.
3. Rewrite the shell test for the menu, and keep the pair assertion.

## Acceptance criteria

- [ ] The paired document has no navigation named Primary and no buttons named Sessions, Projects, or Device outside the menu. Evidence: the App shell Vitest.
- [ ] The closed sessions page shows the sentence "Open the menu to start or continue a session." and does not show the new-session form. Evidence: the same test.
- [ ] Menu still opens Projects, Device, and a session. Evidence: the shell test clicks those rows.
- [ ] The pair page has no Menu button, and the open-session composer still has no border. Evidence: the pair assertion and the voice row test.

## Test strategy

Run `npm test -- src/App.shell.test.tsx src/components/VoiceInputBar.row.test.tsx src/pages/HomePageWorkspace.test.tsx` in `web/`. Review `App.tsx` and `HomePage.tsx` against the vendored guidelines: one skip link, the menu button's name, and no heading that exists only as chrome. Proof is the Vitest output.
