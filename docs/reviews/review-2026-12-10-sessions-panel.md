# Code elevation — Diff and Stop on the open session

- Date: 2026-12-10
- Mode: auto-apply
- Scope: the Diff and Stop move in `web/src/pages/SessionsPanel.tsx` (conversation column versus the Sessions dialog). Callers read only: `web/src/pages/HomePage.tsx` (passes `surface`) and `web/src/pages/SessionsMenu.tsx` (dialog body is `children`). `web/src/components/DiffDrawer.tsx` was read as the surface the Diff button still mounts. Resume, Switch Model, `NewSessionForm`, Connect, and Scan were not moved. Tests were not edited.

## Summary
Reviewed the issue-128 move against all 13 dimensions. Commit `8022d71` cuts the Diff and Stop cluster out of `sessionCatalog` and renders it in the `showConversation` column, above `SessionStream`. The dialog path is unchanged aside from that removal: `menuBody` still renders Connect / Scan and `sessionCatalog`, and `sessionCatalog` still renders `NewSessionForm`, `SessionList`, and `PausedSessionHandoff`.

`showConversation` is `activeSession !== null && surface !== "menu"`. `HomePage` passes `surface="page"` only on the sessions section, and `surface="menu"` on Projects and Device, where that column is not shown. Diff and Stop therefore exist only on the open conversation. They are not children of `SessionsMenu`, whose dialog renders `children({ close })` and whose `closedTargets` are session-title buttons. A closed dialog stays in the DOM, but these controls are outside it.

`showDiff` is still `activeProject?.vcs_type === "git"`. `showStop` is still `sessionCanStop`, which is `running` or `waiting_permission`. The Diff button toggles `diffOpen` and sets `aria-expanded`. The drawer mounts only when `diffOpen && showDiff`, with `projectId={activeSession.project_id}`. Stop is `disabled` while `stopping` and its label is `Stopping…` or `Stop`. `handleStopSession` still posts the id captured at the click and, on rejection, sets `Could not stop this session.` The `activeSessionId` effect still clears `diffOpen`.

Single responsibility holds for the move. The column owns the open-session controls. The dialog owns the list. Open-closed does not bite: status stays the closed set in `isSessionStatus`, and `vcs_type` is still compared to `git`. Liskov and interface segregation do not apply. No subtype was added, and `SessionsPanelProps` is unchanged. Dependency inversion holds. Stop still calls the injected `onEndSession`. The panel does not construct a diff client. `DiffDrawer` still builds the path with `rejectUnsafePathId` and `encodeURIComponent`. DRY holds for the policy. The git gate and the stop gate each exist once. The repeated button class is presentational glue, not a second auth or invariant rule. Names still match the gates. No new branch swallows an error. The Stop `catch` sets the fixed sentence. Separation of concerns holds. The gates stay in the panel. Parsing and the diff request stay in `DiffDrawer`. Git stays behind that drawer.

No injection, unsanitized HTML, secret, or new write path. The project id is the session record's id, not a string built from transcript text. Stop is the same callback as before the move. Testability holds at the existing boundary. The control tests render `SessionsPanel` with fake `onEndSession` and fetch. Nothing here adds `Date.now()` or `new Client()`. The drawer fetch still runs only after Diff is opened. It paints `Loading diff` and does not block the section change. The file list is the drawer’s own stat result, not a new unbounded map in this file. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — Diff closes after the next session paints
- File: `web/src/pages/SessionsPanel.tsx:219`, `web/src/pages/SessionsPanel.tsx:696`
- Smell: `setDiffOpen(false)` runs in an effect on `activeSessionId`. If Diff is open and the next session is also git, the first paint still has `diffOpen` and mounts `DiffDrawer` for the new `project_id`. That starts a stat fetch. The effect then closes it. The move puts that drawer on the visible conversation, so the extra frame is no longer inside the dialog. `showDiff` already hides the drawer when the next project is not git.
- Change: Not applied. Resetting `diffOpen` during render would remove that frame and the extra fetch. That is an observable paint change. The contract tests open Diff only after the session is already current.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — an in-flight Stop is not tied to its session
- File: `web/src/pages/SessionsPanel.tsx:158`, `web/src/pages/SessionsPanel.tsx:299`, `web/src/pages/SessionsPanel.tsx:329`
- Smell: `stopping` and `stopError` are one pair for the whole panel. `handleStopSession` posts the id captured at the click, which is the right session. If the user switches before that post settles, the next running session can show `Stopping…`, and a rejection can set `Could not stop this session.` there. `showSession` clears an error that has already settled and does not clear `stopping`. The move did not change this state.
- Change: Not applied. Ignoring the late result unless that session is still open would change the race. The frozen contract is the sentence and the button on the session that failed while it is still running or waiting.
- Status: deferred

## Tests
Production files were not edited. No test file was edited. The Vitest gate was not run, because this pass made no production commit.

## Follow-ups
None that need a plan. Do not put Diff or Stop back in the dialog. Do not show Diff unless `vcs_type` is `git`. Do not show Stop for `paused_resumable`, `completed`, or `failed`. Do not move Resume, Switch Model, `NewSessionForm`, Connect, or Scan in this issue.
