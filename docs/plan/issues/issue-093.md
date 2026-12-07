---
id: issue-093
title: Restyle the session panel and forms
parent: null
branch: issue/issue-093
deps: [issue-091]
source_tasks: [task-004]
domain: ui
---

# issue-093: Restyle the session panel and forms

## Intent

The session list, the open session header, the new-session form, and the connect card use raw status tokens, accent buttons, and the same rounded card kit. Give them the site materials and the plain status words the rest of the slice uses.

## Inputs

- `web/src/components/SessionList.tsx`, `web/src/pages/SessionsPanel.tsx`, `web/src/pages/NewSessionForm.tsx`, `web/src/components/ConnectProviderCard.tsx`, `web/src/components/ProjectSwitcher.tsx`.
- Status words from the plan: `running` is Thinking, `waiting_permission` is Waiting for you, `paused_resumable` is Paused, `completed` is Done, `failed` is Failed.
- `SessionList.test.tsx` currently expects the raw strings `running` and `waiting_permission`.

## Outputs

- One `statusLabel` helper in `SessionList.tsx`, used by the list and by the session header in `SessionsPanel.tsx`.
- Those screens drop the card kit, uppercase labels, accent fills, and colored status pills. The current project or session is marked by weight and an underline, not by a sky fill.
- Buttons follow the site ink rules. Handlers for start, stop, rescan, and connect stay.

## Sub-tasks

1. Add `statusLabel` and use it in the list and the open session header. Update the list test to the new words.
2. Restyle the panel, form, switcher, and connect card. Keep labels, disabled states, and error sentences.
3. Leave `SessionStream`, permission, diff, handoff, and voice markup for the following issues.

## Acceptance criteria

- [ ] A running row reads Thinking, and a `waiting_permission` row reads Waiting for you. Evidence: updated `SessionList.test.tsx`.
- [ ] The open session header uses those same words, not the raw status token. Evidence: `SessionsPanel` render coverage in the existing controls test, updated if it asserts the raw token.
- [ ] Start, stop, rescan, and connect still post through the same handlers. Evidence: `SessionsPanel.controls.test.tsx` and the connect-card tests.
- [ ] `npm test` in `web/` passes. No websocket or API change.

## Test strategy

Run `npm test` in `web/`. Connected neighbors are the shell (issue-091) and the controls issue that follows. This issue must not change event parsing in `wsClient.ts`.
