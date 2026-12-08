---
id: issue-107
title: Move connect and scan into the menu
parent: issue-105
branch: issue/issue-105
deps: [issue-106]
source_tasks: [task-003]
domain: ui
---

# issue-107: Move connect and scan into the menu

## Intent

Connect / Scan is a setup task. It sits on the session page above the conversation. It belongs in the menu, and the page should not show it.

## Inputs

- `SessionsPanel` renders a button named Connect / Scan, and `ConnectProviderCard` under it.
- The card posts `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers`.
- The menu dialog from issue-105 is the place for actions that are not the conversation.

## Outputs

- The page has no button named Connect / Scan, whether or not a session is open.
- The open menu contains Connect / Scan. The card still scans and still connects a preset.
- When nothing is configured, the card is inside the menu, not on the page.
- A failure still shows the card's existing problem sentence.

## Sub-tasks

1. Render `ConnectProviderCard` inside the dialog and remove the page-level toggle.
2. Keep the rescan and provider posts on the same paths.
3. Move the card tests so they open the menu before they look for Scan again.

## Acceptance criteria

- [ ] The page role query for Connect / Scan is null with a session open and with it closed. Evidence: the connect card Vitest.
- [ ] Opening Menu shows Connect / Scan, and Scan again still posts `/api/v1/capabilities/rescan`. Evidence: the same test.
- [ ] A preset still posts `/api/v1/providers`, and a problem detail still renders. Evidence: the existing preset test, run from the menu.
- [ ] The composer from issue-106 is unchanged: no border class, and Send still posts. Evidence: the voice row test.

## Test strategy

Run `npm test -- src/components/ConnectProviderCard.test.tsx src/components/VoiceInputBar.row.test.tsx` in `web/`. Proof is the Vitest output. No server change.
