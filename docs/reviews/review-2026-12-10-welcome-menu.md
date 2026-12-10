# Code elevation — Welcome session menu

- Date: 2026-12-10
- Mode: auto-apply
- Scope: commit `ad66fa1205e4cee4140b65edf45d7e478c1a09a7` — `web/src/pages/SessionsMenu.tsx`, `web/src/pages/sessions-menu.css`, `web/src/pages/SessionsMenuList.tsx`, `web/src/pages/SessionsPanel.tsx`, `web/src/pages/PausedSessionHandoff.tsx`, `web/src/components/HandoffModal.tsx`. Callers read only: `web/src/pages/HomePage.tsx` (passes `surface` and the connect callbacks) and `web/src/pages/useSessionList.ts` (the page already held). `web/src/components/SessionList.tsx` was read for `statusLabel` and the delete rule. Tests were not edited.

## Summary
Reviewed the Welcome menu against all 13 dimensions. The dialog is still the full viewport (`100dvw` / `100dvh`), headed Welcome, with Close, Escape (`closedby="closerequest"` plus `dialog.close`), and the reduced-motion opacity transition. The body is a column: header, `sessions-menu-scroll`, footer pinned with `flex: none` and `safe-area-inset-bottom`. The accessible name stays `Sessions`. That pair (label `Sessions`, heading `Welcome`) is the locked contract, not a drift.

`SessionsMenuList` renders every loaded row in `useSessionList` order, with title, project name, and `statusLabel`. A row calls `showSession` and `close`. An empty list says "No open sessions". `reloadError` is still `role="alert"`. Delete session stays on the active row only. The footer keys are Create or update session, Create project, and Device. Device still calls `chooseSection("device")`. The other two keys have no handler. There is no Settings key and no Sessions or Projects section button.

The dialog does not mount `NewSessionForm`, `ProjectSwitcher`, Connect / Scan, or a text field. `New session` and the form stay on the empty page catalog. Diff and Stop stay in the open conversation column. Resume stays inside the dialog for `paused_resumable` when a checkpoint summary exists. `modelSwitch={false}` on that path, and `HandoffModal` mounts Switch Model only when `modelSwitch !== false`, so omitted callers still show it and this menu does not.

Single responsibility holds for the split. `SessionsMenu` owns chrome and dismiss. `SessionsMenuList` owns the rows. `SessionsPanel` still decides the loaded rows, the open path, and when Resume is shown. Open-closed does not bite: section ids stay the closed union, and the new keys are not a switch over every section. Liskov holds. `modelSwitch` exists only on the paused variant, and the status switch still ends in `never`. Dependency inversion holds. Start, stop, and delete stay injected. Resume still posts through the existing `apiPost` path, which rejects an unsafe session id. The menu does not construct a client. `new RoamWSClient` stays on the open-session effect.

DRY holds for policy. Status text is `statusLabel` once. Stop and delete each keep one failure sentence. The row markup resembles `SessionList` on purpose: sharing that component would put `ProjectSwitcher` back in the dialog. Naming matches the keys. No new branch swallows a failure. The refresh alert is the list alert. Stop and delete still set their fixed sentences. Separation holds. Geometry is in `sessions-menu.css`. Rows are not SQL or HTML templates.

No injection, unsanitized HTML, secret, or new write path. Titles, project names, status, and errors are text nodes. The Create keys do not post. Session ids on resume, handoff, and stop still go through `rejectUnsafePathId`. Testability holds at the existing boundary. Nothing in the menu reads `Date.now()` or constructs a client. The list is the page `GET /api/v1/sessions` already returned. The client sends no `limit`, and the store treats that as `defaultPageLimit` (50), so the `.map()` is that page inside the menu scroller, not an uncached fetch on open and not an unbounded query. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Interface segregation — connect callbacks stay required and unread
- File: `web/src/pages/SessionsPanel.tsx:55`, `web/src/pages/SessionsPanel.tsx:136`
- Smell: `onRescan` and `onConnectProvider` are still required on `SessionsPanelProps`. The component no longer destructures them. Connect / Scan left the dialog, and nothing else in the panel calls them. `HomePage` and the panel tests still pass real callbacks. That is unused required surface, not a dummy no-op that hides a failed write.
- Change: Not applied. Dropping the props is a public API change. Call sites and tests would stop typechecking, and this pass does not edit tests or put Connect / Scan back.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — the initial workspace failure sits under the dialog
- File: `web/src/pages/SessionsPanel.tsx:467`, `web/src/pages/SessionsMenuList.tsx:31`, `web/src/pages/sessions-menu.css:1`
- Smell: A failed refresh still renders `reloadError` inside the list. The initial `useWorkspaceData` failure is a different string, rendered as a page alert only when `surface !== "menu"`. The dialog is `position: fixed` over the viewport, so while Welcome is open that page alert is covered. An empty held page then also shows "No open sessions". Closing the dialog shows the page alert again. The failure is not dropped.
- Change: Not applied. The empty line is the contract for an empty held list, and the in-dialog alert is the refresh alert. Copying the page alert into the dialog would change what an open Welcome says. The frozen empty-list checks do not ask for that.
- Status: deferred

### [NICE-TO-HAVE] Performance and data access — a long project name can widen the row
- File: `web/src/pages/SessionsMenuList.tsx:73`, `web/src/pages/sessions-menu.css:43`
- Smell: Title can shrink (`min-w-0 truncate`). Project name and status are `shrink-0`. The button is a flex item whose default `min-width: auto` follows that text. `.sessions-menu-scroll` is `overflow: auto`, so a long project name can make the whole list scroll sideways instead of keeping the row inside the column. This is one page of rows, not an unbounded query.
- Change: Not applied. Letting the project name truncate would be a layout change. The row contract is that the project name is present as text, which it already is. Not a query, a cache, or a fetch on open.
- Status: deferred

## Tests
Production files were not edited. No test file was edited. The Vitest gate and `frozen_tests.py` were not run, because this pass made no production commit.

## Follow-ups
None that need a plan. Do not put the new-session form, Connect / Scan, or Switch Model back in the Sessions dialog. Do not wire Create or update session or Create project here. Do not move Diff or Stop. Device may keep `chooseSection("device")`. Resume stays for a paused session.
