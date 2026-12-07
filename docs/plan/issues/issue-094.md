---
id: issue-094
title: Restyle session controls to the site
parent: null
branch: issue/issue-094
deps: [issue-093]
source_tasks: [task-004]
domain: ui
---

# issue-094: Restyle session controls to the site

## Intent

Permission, diff, handoff, voice, and rich blocks still use accent fills and tinted panels inside the session. Restyle those controls to the site buttons and hairline rules without changing what they submit.

## Inputs

- `web/src/components/PermissionCard.tsx`, `DiffDrawer.tsx`, `HandoffModal.tsx`, `VoiceInputBar.tsx`, `RichBlockCard.tsx`.
- Their existing tests for allow, deny, stop, handoff submit, voice listen and send, and rich-block copy.
- Site button rules already adopted by issue-093.

## Outputs

- Those components use ink primary buttons, quiet secondary buttons, and a rule instead of a danger or accent wash.
- Allow still allows, deny still denies, Diff still opens, handoff still submits the selected model, voice still shows listening and send, and a rich block still copies.
- If a control is already a native `<dialog>`, it stays a dialog opened with `showModal()`. This issue does not change focus behavior.

## Sub-tasks

1. Restyle permission and diff, including the error sentence and the 44px targets.
2. Restyle handoff and voice. Keep every state label the tests already look for.
3. Restyle rich blocks. Do not change the block kinds.

## Acceptance criteria

- [ ] Allow and deny each post once and keep their accessible names. Evidence: `PermissionCard` tests.
- [ ] Handoff submit, voice listen and send, and rich-block copy still pass their current tests after the class change. Evidence: those Vitest files.
- [ ] The Diff button still opens the drawer. Evidence: `SessionsPanel` controls test.
- [ ] None of these files introduce a sky, emerald, or red-wash utility. Evidence: `npm test` in `web/` and the class lists in the edited files.

## Test strategy

Run `npm test` in `web/`. Do not edit `SessionStream.tsx` here. The stream issue owns that file. Connected session header and status words stay as issue-093 left them.
