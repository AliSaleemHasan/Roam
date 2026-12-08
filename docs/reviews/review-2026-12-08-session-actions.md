# Code elevation — session actions

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/pages/SessionsPanel.tsx` (the open-session menu and the Diff, Stop, Resume, and Switch Model block). Callers read only for interfaces: `HomePage` passes `endSession`; `stopSession` posts `/api/v1/sessions/{id}/stop` after `rejectUnsafePathId`; `PausedSessionHandoff` and `HandoffModal` still own Resume and Switch Model; `DiffDrawer` still owns the diff read. `VoiceInputBar`, `SessionsMenu`, and tests were not edited.

## Summary
Reviewed the move of Diff, Stop, Resume, and Switch Model into the Sessions dialog against all 13 dimensions. The open-session column no longer renders the `{agent} · {model}` heading or the id line. Those four controls render only from `sessionCatalog`, and that catalog is mounted in the dialog while a session is open. The idle page still calls `sessionCatalog(null)` only when no session is open and the menu is collapsed, and the action block requires `activeSession !== null`, so the page does not show the buttons. A closed `<dialog>` stays `display: none`.

`showDiff` is still `activeProject?.vcs_type === "git"`. `sessionCanStop` is still `running` or `waiting_permission`, and that is the only Stop in this block. `PausedSessionHandoff` still passes `paused_resumable`, so `HandoffModal`'s running `StopControl` is not mounted. Resume and Switch Model still require that status and a non-null `checkpointSummary`. Stop still calls `onEndSession`. Diff still toggles `DiffDrawer` for `activeSession.project_id`. Switch Model still opens its dialog from the handoff control, with the agent, model, and note fields. Permission cards stay in the column. Delete still opens `DeleteSessionDialog`. `VoiceInputBar` was not edited: the field is named Message, the placeholder is `Message…`, and Press to speak still shows only the hidden microphone. Connect / Scan stays in `menuBody` inside the dialog. No navigation rail was added.

Single responsibility holds at this boundary. `sessionCanStop` only answers whether Stop is legal. The panel still decides which session is open and which of the four controls the dialog shows. Open-closed does not bite: status stays the closed `SessionStatus` union, and `vcs_type` is still compared to `git`. Liskov and interface segregation do not apply. There is no subtype. `onEndSession` is the only new call from the moved Stop button, and it was already a prop. Dependency inversion holds. Start, stop, delete, rescan, and connect stay injected. `new RoamWSClient` stays in the existing open-session effect. The actions test fakes `fetch` and `WebSocket` above that client.

DRY and KISS hold for policy. The stop rule is `sessionCanStop` once. The git rule is `showDiff` once. The ink classes on Diff and Stop are the same presentational glue the controls already used, not a second authz check. Names stay Diff, Stop, Stopping…, Resume, and Switch Model. Cyclomatic complexity is those two predicates plus the paused-and-checkpoint clause. Nothing in the move is unreachable. The Stop catch is not empty: it still sets `Could not stop this session.` and clears `stopping` in `finally`. Resume and handoff failures stay on those controls via `HandoffModal`. Separation of concerns holds. The gates stay in the panel. The diff read stays in `DiffDrawer`. Resume and handoff stay in `HandoffModal`. Menu geometry stays in `sessions-menu.css`.

No injection, unsanitized HTML, secret, or new write path. The stop id still goes through `rejectUnsafePathId` before `/stop`. The diff id still goes through `rejectUnsafePathId` and `encodeURIComponent`. Titles, the checkpoint summary, and the stop sentence are text nodes. The route stays the existing authenticated stop. Testability holds. The gates are the actions test, which was not edited. There is no new `Date.now()` and no `new Client()` in the action block. Opening Diff still paints `Loading diff` from the existing drawer effect. That fetch does not block a route change. Session rows stay one server page. Socket frames still go to the virtualized `SessionStream`.

The dominant risk is a drive-by that puts Diff, Stop, Resume, or Switch Model back on the page, restores the agent-model heading or the id line, or puts Connect / Scan on the page. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — a failed Stop is covered by the menu that owns the button
- File: `web/src/pages/SessionsPanel.tsx:413`, `web/src/pages/SessionsPanel.tsx:533`
- Smell: Stop now lives in the modal Sessions dialog. `handleStopSession` still writes `Could not stop this session.` into the page column, above the composer. While the dialog is open that column is inert, so the button returns from Stopping… to Stop with no sentence inside the dialog. Resume and Switch Model failures stay next to those buttons because `HandoffModal` renders them.
- Change: Not applied. Moving the sentence into the menu would drop the alert above the composer. Closing the menu on failure would change dismiss behavior. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — the paused gate is written twice in the action block
- File: `web/src/pages/SessionsPanel.tsx:396`, `web/src/pages/SessionsPanel.tsx:430`
- Smell: The section renders when Diff, Stop, or (`paused_resumable` and a checkpoint) applies. The handoff mounts under that same paused-and-checkpoint expression again. The two copies sit next to each other, so they are not a second authz rule, but only the inner copy mounts Resume and Switch Model.
- Change: Not applied. Naming the predicate once would not change the gates. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — Diff closes after the next session paints
- File: `web/src/pages/SessionsPanel.tsx:168`, `web/src/pages/SessionsPanel.tsx:427`
- Smell: `setDiffOpen(false)` still runs in an effect on `activeSessionId`. If Diff is open and the next session is also git, the first paint still has `diffOpen` and mounts `DiffDrawer` for the new `project_id` inside the dialog. That starts a stat fetch. The effect then closes it. `showDiff` already hides the drawer when the next project is not git. This is the same race as the diff-stop review; the drawer now sits in the menu instead of the page column.
- Change: Not applied. Resetting `diffOpen` during render would remove that frame and the extra fetch. That is an observable paint change. This pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited, so the actions test and `tsc` were not run.

## Follow-ups
None for this gate. Do not put Diff, Stop, Resume, or Switch Model back on the open-session page. Do not restore the agent-model heading or the id line. Do not show Diff unless `vcs_type` is `git`. Do not show Stop unless the status is `running` or `waiting_permission`. Do not show Resume or Switch Model unless the session is `paused_resumable` and the checkpoint summary is loaded. Do not put Connect / Scan on the page. Do not add a navigation rail. Do not border the Message field or replace the Press to speak icon with visible text. Leave the covered Stop sentence, the repeated paused predicate, and the post-paint Diff reset unless a later issue asks for that behavior.
