---
id: issue-108
title: Move session actions into the menu
parent: issue-105
branch: issue/issue-105
deps: [issue-107]
source_tasks: [task-004]
domain: ui
---

# issue-108: Move session actions into the menu

## Intent

The open session still introduces itself with the agent, the model, and the session id, then offers Diff, Stop, Resume, and Switch Model. Those leave the conversation. The menu already names each session. The actions sit on the open session's section there.

## Inputs

- `SessionsPanel` renders the heading `{agent} · {model}`, the id line, Diff, and Stop.
- `PausedSessionHandoff` renders Resume and Switch Model when the status is `paused_resumable`.
- Diff is allowed only when `project.vcs_type` is `git`. Stop is allowed only while status is `running` or `waiting_permission`.
- Delete session already lives on the menu row and keeps its confirm dialog.

## Outputs

- The open session document has no heading of the agent and model, no id line, and no buttons named Diff, Stop, Resume, or Switch Model.
- The open menu shows Diff only for a git project, Stop only while stop applies, and Resume plus Switch Model only while the session is paused. They call the same routes.
- Permission cards stay in the transcript. A failed action still shows one short alert above the composer.
- Switch Model still opens its dialog from the menu, with the agent, model, and note fields.

## Sub-tasks

1. Remove the header cluster from the open session.
2. Render Diff, Stop, Resume, and Switch Model in the menu under the open session, with the same gates.
3. Retarget the chrome tests from the page to the open menu.

## Acceptance criteria

- [ ] An open running session's page has no Diff, Stop, Resume, or Switch Model button, and no agent-model heading. Evidence: a Sessions panel Vitest.
- [ ] The open menu shows Stop while running, hides it once paused, and shows Resume and Switch Model only then. Evidence: the chrome test.
- [ ] Diff is in the menu only when `vcs_type` is `git`. A non-git project has no Diff button. Evidence: the same test.
- [ ] Permission cards still render in the transcript, and Delete session still asks before it calls DELETE. Evidence: the existing permission and delete tests.

## Test strategy

Run `npm test -- src/components/sessionControls.chrome.test.tsx src/pages/SessionsPanel.controls.test.tsx src/pages/SessionsPanel.delete.test.tsx` in `web/`. Proof is the Vitest output. Routes stay `POST /stop`, `POST /resume`, `POST /handoff`, and the existing diff read.
