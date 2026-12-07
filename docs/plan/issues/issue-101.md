---
id: issue-101
title: Open a session on the whole page
parent: null
branch: issue/issue-101
deps: []
source_tasks: [task-004]
domain: ui
---

# issue-101: Open a session on the whole page

## Intent

An open session is stacked under the start form and the session list, inside a short `h-96` transcript. Once a session is open, the conversation fills the page, and the list and the start form move into a left menu.

## Inputs

- `SessionsPanel.tsx`, `SessionList.tsx`, and `NewSessionForm`. The shell nav from issue-091 stays: top bar when wide, bottom bar when narrow.
- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`. `verifySessionsScenario` waits for `h1` Sessions and for Project, Agent, and Model outside a dialog. `runLiveMvpScenario` does that again after a session exists, then looks for an `h2` containing the agent id, `aria-label="Session stream"`, `aria-label="Terminal"`, and a form with Send.
- `SessionsPanel.controls.test.tsx` and `SessionsPanel.status.test.tsx` click session rows on the open page. Record a frozen-test allow before editing them.

## Outputs

- With no session open, the Sessions tab still shows `h1` Sessions, the start form, and the list.
- With a session open, that heading, the form, and the list are not in the page column. The column is a slim bar, the transcript (`className` fills the remaining height, not `h-96`), permission cards, the paused handoff, and `VoiceInputBar`. The bar keeps an `h2` whose text includes the agent id, and the status word from `statusLabel`.
- A button named Sessions, with `aria-expanded`, opens a modal `<dialog aria-label="Sessions">` via `showModal()`. The dialog holds the start form and `SessionList`. Choosing a session closes it and shows that session. Close, Escape, and a backdrop tap dismiss it. Do not set `role="dialog"` or trap focus by hand.
- `dialog:modal` uses `overscroll-behavior: contain`. `dialog::backdrop` uses `overflow: hidden` and `overscroll-behavior: contain`. The slide is a `transform` only inside `prefers-reduced-motion: no-preference`. Reduced motion is opacity. Stop, Diff, and the composer markup stay as they are for later issues.

## Sub-tasks

1. When a session is open, hide the page heading, the form, and the list, and let the transcript fill the column. Keep the agent `h2`.
2. Add the sessions dialog with the form, the list, Close, Escape, and backdrop dismiss, plus the scroll and motion rules above.
3. Update the Sessions panel tests and the ui-e2e waits so an open session is found through the menu, while the empty Sessions tab still exposes `h1` Sessions and the start labels.

## Acceptance criteria

- [ ] An open session page has no `h1` Sessions and no session list in the page column, and it has a button named Sessions. Evidence: the updated panel test.
- [ ] Activating that button opens a dialog named Sessions that contains the session rows and the start form. Choosing a row closes the dialog and shows that session's `h2`. Evidence: the same test.
- [ ] Escape closes the dialog and returns focus to the Sessions button. Evidence: the same test.
- [ ] `verifySessionsScenario` still passes with no session open, and `runLiveMvpScenario` reaches the grok `h2` and the Send form after the menu change. Evidence: `control-roam.sh ui -- all` after `make build-pwa`.

## Test strategy

Run the Sessions panel Vitest files from `web/` with `web/node_modules` vitest, then `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- all` after `make build-pwa`. Use a new `ROAM_VERIFY_RUN_ID`. Connected checks are the shell nav (Sessions, Projects, Device still switch routes) and the live scenario's Project, Agent, Model, and Start session labels. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`.
