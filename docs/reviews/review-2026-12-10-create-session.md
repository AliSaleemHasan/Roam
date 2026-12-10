# Code elevation — Create or update session dialog

- Date: 2026-12-10
- Mode: auto-apply
- Scope: commit `70f2647042140ff1b5575c2b358253d7f1ac985f` — `web/src/pages/CreateSessionDialog.tsx`, `web/src/pages/SessionsMenu.tsx`, `web/src/pages/SessionsPanel.tsx`. Callers and ports read only: `web/src/pages/HomePage.tsx` (passes `onRescan`, `onConnectProvider`, and `surface`), `web/src/pages/useActiveSession.ts` (the checkpoint string), `web/src/pages/NewSessionForm.tsx`, `web/src/pages/PausedSessionHandoff.tsx`, `web/src/components/HandoffModal.tsx`, `web/src/components/ConnectProviderCard.tsx`, `web/src/pages/DeleteSessionDialog.tsx` (the existing imperative dialog), and `internal/server/handlers_providers.go` (`validateConnectProviderRequest`). Tests were not edited.

## Summary
Reviewed the create-dialog move against all 13 dimensions. The Create or update session key is the only new menu action. Its click dismisses the Welcome dialog, then calls `onCreateSession`. `SessionsPanel` points that callback at `CreateSessionDialogApi.open`. Escape (`closedby="closerequest"` plus the dialog `close` event) and the Close button both clear `shown` and leave the menu closed. The dialog is not mounted from `SessionsMenu` children, so the form is not back in the Sessions dialog.

`shown` mounts `NewSessionForm` before `showModal`. A resolved `POST /api/v1/sessions` closes the dialog and calls `showSession`. A rejection still stays in the form alert; `handleStartSession` does not catch it. The empty-page New session button still reveals the same form on the catalog. Create project is still a footer button with no handler. Diff and Stop stay in the open conversation column.

Switch Model is `modelSwitch` on `PausedSessionHandoff` inside this dialog only. The menu copy passes `modelSwitch={false}`, so Resume stays on Welcome and Switch Model does not. Both copies use one `pausedSwitch`: the open session is `paused_resumable` and `checkpointSummary !== null`. That is the same gate the menu used before this commit. Connect / Scan uses the previous rule, moved rather than copied: the toggle exists only when an agent or provider is already configured, the card follows `setupOpen`, and with no configured target the card shows and the toggle does not. `onRescan` and `onConnectProvider` are read again. They were required and unused after Connect left the menu.

Single responsibility holds for the split. `SessionsMenu` still owns chrome and dismiss. `CreateSessionDialog` owns this dialog's open, close, and the three blocks the issue put there. `SessionsPanel` still decides which session is open and when `pausedSwitch` is set. Open-closed does not bite: section ids stay the closed union, and status stays the closed `SessionStatus` set. Liskov holds. `modelSwitch` defaults to on inside `HandoffModal` (`!== false`); this menu passes false and this dialog passes true. Interface segregation holds. Every create-dialog prop is read. The optional menu callback is read and is a no-op only when a caller omits it. The panel does not omit it. Dependency inversion holds. Start, rescan, and connect stay injected. The dialog does not construct a client or post a URL itself. Handoff still goes through `apiPost` and `rejectUnsafePathId`. Provider scheme and userinfo checks stay in `validateConnectProviderRequest`.

DRY holds for policy. The configured-target rule lives once. The paused gate lives once. `CONTROL_CLASS` and the connect button class are presentational copies of the menu and the old inline class, not a second show/hide rule. Naming matches the keys. `pausedSwitch` is null when Switch Model should stay hidden. Cyclomatic complexity is those guards. No new branch is unreachable, and none swallows a failure. `close` before `showModal` skips `onClose`, but that window is the same open, while `setupOpen` is still false. The effect has no cleanup on purpose: Strict Mode would run it, `dialog.close()` would fire `onClose`, and `onClose` would set `shown` false and shut the dialog it just opened. Error encapsulation is unchanged. Form, card, and handoff keep their own alerts. Separation holds. Menu markup stays in `SessionsMenu`. The new dialog does not embed SQL or a fetch.

No injection, unsanitized HTML, secret, or new write path. Titles, the prompt, errors, and the server URL are text nodes or a JSON body on the existing posts. Testability holds at the panel boundary. Nothing here reads `Date.now()` or calls `new Client()`. The dialog effect calls `showModal` only. It is not an uncached `useEffect` plus `fetch`, and it does not block the menu closing. The form's project options are the workspace list already loaded. The session rows stay one server page inside the menu scroller. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — the dialog publishes its API during render
- File: `web/src/pages/CreateSessionDialog.tsx:85`
- Smell: `apiRef.current` is assigned in the render body. `close` is a new function each render. A discarded render can store a close React did not commit. `DeleteSessionDialog` already publishes `open` the same way, and the menu click reads the ref after commit. The write is visible. It is not an authorization check.
- Change: Not applied. Moving the assignment into an effect would change when `open` appears. The panel calls it from the menu click, which is after paint. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Naming — a loaded empty brief counts as a checkpoint
- File: `web/src/pages/SessionsPanel.tsx:398`, `web/src/pages/useActiveSession.ts:238`
- Smell: `useActiveSession` returns `null` until the detail is loaded for that id, and `latest_checkpoint?.summary_brief ?? ""` after that. A missing checkpoint and a checkpoint with no brief are both `""`. `pausedSwitch` treats any non-null string as a summary, so a paused session whose detail loaded without a brief still mounts Resume in the menu and Switch Model in the create dialog, with an empty paragraph. The two controls share that one gate. It is not a second, looser rule for Switch Model.
- Change: Not applied. Requiring a non-empty string would also hide Resume in Welcome for that loaded detail. The hook is outside this commit, and it cannot tell "no checkpoint" from "empty brief". The frozen menu behavior is the `!== null` gate.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the closed menu keeps a second handoff mounted
- File: `web/src/pages/SessionsPanel.tsx:438`, `web/src/pages/CreateSessionDialog.tsx:154`
- Smell: Welcome's children stay mounted while its dialog is closed (`display: none`). Opening Create or update session mounts a second `PausedSessionHandoff` for the same session: Resume with `modelSwitch={false}` in the menu, Resume and Switch Model in the create dialog. The hidden copy does not fetch. Checkpoint text is already in memory. Switch Model is still only the dialog copy, and only when `pausedSwitch` is set.
- Change: Not applied. Unmounting the menu handoff would remove Resume from Welcome. Unmounting the dialog handoff would remove Switch Model. Neither belongs in this pass.
- Status: deferred

## Tests
Production files were not edited. No test file was edited. The Vitest gate and `frozen_tests.py` were not run, because this pass made no production commit.

## Follow-ups
None that need a plan. Do not put the new-session form back in the Sessions dialog. Do not wire Create project. Do not move Diff or Stop. Keep Switch Model only for a paused session with a checkpoint, inside the create dialog. Leave the render-time dialog API, the loaded-empty checkpoint gate, and the second hidden handoff unless a later issue asks for that behavior.
