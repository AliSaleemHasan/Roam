# Code elevation — delete button

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/api/client.ts`, `web/src/components/SessionList.tsx`, `web/src/pages/DeleteSessionDialog.tsx`, `web/src/pages/HomePage.tsx`, `web/src/pages/SessionsPanel.tsx`, `web/src/pages/useWorkspaceData.ts`, and the list collaborator `useSessionList` (`replaceSessions` / `reload`). Tests were not edited.

## Summary
Reviewed the open-session Delete control against all 13 dimensions and the frozen contract. The button is rendered only for the row whose id is `activeSessionId`, and only when the menu passes a `close` and `onDeleteSession` is defined. The idle catalog passes `close === null`, so the button is absent there. The Projects page never receives it.

Confirm is a native `<dialog>` opened with `showModal`. The element has no `role="dialog"`, no focus trap, and no Escape listener. The title is "This session will be removed. The project folder stays." Cancel calls `preventDefault` and `close` and does not call `onConfirm`. Escape is the dialog's own cancel path, which also does not call `onConfirm`. Confirm closes, then `deleteSession` sends `DELETE /api/v1/sessions/{id}` with `credentials: "same-origin"` after `rejectUnsafePathId` (`/^[A-Za-z0-9_-]+$/`). A non-ok response throws `ApiError` from problem+json. On success the workspace hook filters that id out of `sessions` and does not write `projects`. The panel sets `activeSessionId` to null only when it still matches, so the conversation closes and the Sessions home returns. The project row stays because project state is untouched. A rejection sets one alert, `Could not delete this session.`, and leaves the session open. `statusLabel`, the git Diff gate, the `sessionCanStop` Stop gate, and `VoiceInputBar` were not changed.

Single responsibility holds. The dialog only confirms, the client only sends DELETE, the hook only drops the row, and the panel still owns which session is open. Open-closed, Liskov, and interface segregation do not bite: there is no new variant switch and no subtype, and a missing `onDeleteSession` omits the button instead of installing a dummy. Dependency inversion holds at the tested boundary. The panel takes the callback; the delete test fakes `fetch`. DRY holds for policy. The alert sentence exists once. The path-id allowlist is the same check `getSession` and `stopSession` already use. The repeated button class is presentational glue. Names match the request. The guards in `handleDeleteSession` are reachable, and the catch is not empty: it sets the fixed sentence. Error encapsulation holds. `deleteSession` still throws `ApiError`; the panel collapses every failure to the one sentence the contract requires, which is the same shape as Stop. Separation of concerns holds. The request stays in the client, the list update stays in the hook, and the menu gate stays in the panel.

No injection, unsanitized HTML, secret, or new server write path. The id is allowlisted before it is interpolated. The copy and the alert are text nodes. The route remains the existing authenticated `DELETE`. There is no new `Date.now()` and no `new Client()` in the panel. The delete fetch is a mutation, not an uncached screen load. The session rows are the existing menu list, not a new unbounded scroll. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — delete failure state is one pair for the whole panel
- File: `web/src/pages/SessionsPanel.tsx:243`, `web/src/pages/SessionsPanel.tsx:277`
- Smell: `showSession` clears `stopError` and does not clear `deleteError`. A failed delete leaves `Could not delete this session.` on the next session. `deletingRef` ignores a second confirm until the first request settles. The in-flight id is the local `sessionId`, so a later `openDeleteConfirm` does not retarget that request. The ignored confirm is silent.
- Change: Not applied. Clearing the alert on switch, or sending the overlapping DELETE, changes a race the frozen failure test does not cover. That test stays on the session that failed and expects one alert.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — a late session list can put the deleted row back
- File: `web/src/pages/useWorkspaceData.ts:158`, `web/src/pages/useSessionList.ts:29`
- Smell: `deleteSession` filters the id after 204. `useSessionList.reload` then `replaceSessions` replaces the whole list with whatever `listSessions` returned. `PausedSessionHandoff` calls `reload`. A list response fetched before the DELETE and applied after the filter restores the row the server already removed.
- Change: Not applied. Ignoring that late list would change handoff refresh. The frozen delete test does not overlap a reload.
- Status: deferred

## Tests
Production files were not edited.

`cd web && ./node_modules/.bin/vitest run src/pages/SessionsPanel.delete.test.tsx src/pages/SessionsPanel.dialog.test.tsx src/pages/SessionsPanel.controls.test.tsx`

```
✓ src/pages/SessionsPanel.dialog.test.tsx (1 test)
✓ src/pages/SessionsPanel.delete.test.tsx (4 tests)
✓ src/pages/SessionsPanel.controls.test.tsx (5 tests)

 Test Files  3 passed (3)
      Tests  10 passed (10)
```

No test file was modified.

## Follow-ups
Do not add `role="dialog"`, a manual focus trap, or an Escape handler on the confirm. Do not replace `Could not delete this session.` with the problem detail. Do not remove the project row, and do not show Delete session on a row that is not the open session or on the Projects page. Do not clear `deleteError` from `showSession`, and do not drop a late `replaceSessions`, unless that race is an accepted contract change.
