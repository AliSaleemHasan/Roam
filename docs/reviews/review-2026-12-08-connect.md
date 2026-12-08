# Code elevation — connect

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/pages/SessionsPanel.tsx`, `web/src/pages/SessionsMenu.tsx`, `web/src/components/SessionList.tsx`. Callers read only for interfaces: `HomePage` is the only production `SessionsPanel` caller and passes `onRescan` and `onConnectProvider` through; `SessionsPanel` is the only production caller of `SessionsMenu` and `SessionList`. `useSessionList` and `useWorkspaceData` supply the list and those two posts. `ConnectProviderCard` is the card the menu renders. Tests were not edited.

## Summary
Reviewed the connect move against all 13 dimensions. `Connect / Scan` and `ConnectProviderCard` are rendered only from `menuBody`, and `menuBody` is only the `SessionsMenu` children render. Those children sit inside `<dialog aria-label="Sessions">`. A closed dialog is `display: none`, so a page role query does not see the button. The idle page mounts one `SessionsMenu`. An open session unmounts that one and keeps the header `SessionsMenu` beside Diff and Stop. Resume and Switch Model stay in `PausedSessionHandoff` in the session column, not in the dialog. The composer is still `VoiceInputBar` at the bottom of that column. The catalog (`NewSessionForm` and `SessionList`) stays on the idle page and moves into the dialog only while a session is open or the menu is expanded. It was not removed.

When agents or providers already exist, the dialog shows the Connect / Scan toggle and the card follows `setupOpen`. When none exist, the card is in the dialog with no toggle. Scan again still calls `onRescan`, which posts `/api/v1/capabilities/rescan`. A preset still calls `onConnectProvider`, which posts `/api/v1/providers`. A failure still renders the card's alert. Success only clears `setupOpen`.

Single responsibility holds at this boundary. `SessionsMenu` opens, names, and dismisses the dialog. `SessionList` filters one project's rows and labels the five statuses. `SessionsPanel` decides when the catalog and the connect card sit in the dialog. Open-closed does not bite: section ids stay the projects/device const union, and status stays the closed `SessionStatus` union. `statusLabel` is still the only word list. Liskov and interface segregation do not apply. There is no subtype. Every `SessionsMenu` prop is read. `SessionList` reads `onDeleteSession` only to show Delete session on the active row. Dependency inversion holds. Start, stop, delete, rescan, and connect stay injected. The card does not fetch the server URL. Scheme and userinfo checks stay on `validateConnectProviderRequest`. `new RoamWSClient` stays inside the existing open-session effect. The connect tests fake `fetch` and `WebSocket` above that client.

DRY and KISS hold for policy. Rescan and connect are not copied in the panel. The idle menu and the header menu are two mounts of one component, not two authz rules. The selected-row underline is presentational glue, not a status word. Names stay Menu, Connect / Scan, Scan again, Diff, and Stop. Cyclomatic complexity is the configured-target guard and early returns in `openMenu`, `dismiss`, and `pointerOutside`. Stop and delete still set the contract alert and clear the busy flag in `finally`. Unknown live `statusState` values are ignored. An unknown REST status still falls back to `paused_resumable` before the label, which is the existing closed-world default, not an empty catch. Rescan and connect failures stay in the card via `formatApiError`.

Separation of concerns holds. Menu markup is in `SessionsMenu`. Drawer geometry stays in `sessions-menu.css`. The provider form stays in `ConnectProviderCard`. HTTP stays in the API client. No injection, unsanitized HTML, secret, or new write path. Session titles, section labels, errors, and the server URL are text nodes. The Projects and Device ids are the const union, not a user-supplied URL. Testability holds. There is no new `Date.now()` and no `new Client()` on the connect path. Session rows are one server page: an omitted `limit` becomes `parseLimit` 0, then `defaultPageLimit` 50, and `maxPageLimit` is 500. The list is not an unbounded `ScrollView` map. Socket frames still go to the virtualized `SessionStream`. The panel does not load screen data with `useEffect` plus `fetch`. The workspace caller paints `Loading workspace…` and loads capabilities, projects, and sessions with `Promise.all`.

The dominant risk is a drive-by that puts Connect / Scan back on the page, moves Diff, Stop, Resume, or Switch Model into the dialog, or removes the composer or the catalog. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — the catalog writes the menu close ref during render
- File: `web/src/pages/SessionsPanel.tsx:329`
- Smell: `sessionCatalog` assigns `menuCloseRef.current = close` while producing elements. Delete later calls that ref. A discarded render can store a close function the committed tree did not keep. The assignment is visible. It is not an authorization check, and the delete tests drive the committed tree.
- Change: Not applied. Moving the write into an effect would change when delete closes the menu. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — a click on the dialog box dismisses the connect card
- File: `web/src/pages/SessionsMenu.tsx:105`, `web/src/pages/sessions-menu.css:1`
- Smell: `onDialogClick` dismisses when `event.target === event.currentTarget`. Backdrop clicks do target the dialog, which is the right light-dismiss signal, but so does a click on the dialog's own box. The drawer is that box (`top: 0; bottom: 0`), and the inner column does not fill it. Connect / Scan, the card, and its problem sentence now live in that column, so empty space below them also closes the menu and drops the alert. `pointerOutside` already treats a point inside the border box as inside, and that check runs only in the legacy `closedBy` polyfill.
- Change: Not applied. Tightening the click predicate would change dismiss behavior. It is not an authz or status invariant.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — open-session chrome is reported after paint
- File: `web/src/pages/SessionsPanel.tsx:172`, `web/src/pages/HomePage.tsx:52`
- Smell: `onConversationChange(activeSession !== null)` still runs in an effect. The first paint after choosing a row still has the idle Sessions heading. The effect then clears it. A section change away from Sessions still clears the flag during render. The steady state matches the contract: the header Menu, Diff, and Stop stay on the open session, and Connect / Scan stays in the dialog.
- Change: Not applied. Calling the parent setter from `showSession` would remove that frame. That is an observable paint change, and this pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — current-item classes are copied on the session row
- File: `web/src/components/SessionList.tsx:130`
- Smell: The selected session inlines `font-[650] text-fg underline decoration-2 underline-offset-[0.28rem]`. The selected project tab and the selected provider preset use the same presentational string. It is not the status-word policy. `statusLabel` stays the only place those words are chosen.
- Change: Not applied. A shared constant would not remove a side effect, and this pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited, so the connect test command was not run.

## Follow-ups
None for this gate. Do not put Connect / Scan or `ConnectProviderCard` back on the page. Do not move Diff, Stop, Resume, or Switch Model. Do not remove `VoiceInputBar` or the catalog. Leave the render-time close ref, the dialog-box dismiss, the post-paint conversation flag, and the current-row class glue unless a later issue asks for that behavior.
