# Code elevation — closed menu

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/App.tsx`, `web/src/pages/HomePage.tsx`, `web/src/pages/SessionsMenu.tsx`, `web/src/pages/SessionsPanel.tsx`. Callers read only for interfaces: `main.tsx` mounts `App`; `useAppSession` supplies `session`, `section`, `selectSection`, and `completePairing`; `HomePage` is the only production `SessionsPanel` caller; `SessionsPanel` is the only production `SessionsMenu` caller; `useWorkspaceData` supplies the workspace load. Tests were not edited.

## Summary
Reviewed the menu-only paired shell against all 13 dimensions. `App` no longer renders a navigation named Primary. The pair branch returns `PairPage` before `HomePage`, and the checking branch returns the status line, so neither gains a Menu button. A paired page has one skip link, one `main#main-content`, and one button named Menu. The closed sessions page is that button plus the sentence "Open the menu to start or continue a session." The section `h1` stays (Sessions, Projects, or Device). The new-session form and the session list are not in the page column.

`SessionsMenu` is one `<dialog aria-label="Sessions">` opened with `showModal`. Its rows are Sessions, Projects, and Device. Choosing one calls `dialog.close()` and then `onSelectSection`. Projects still mounts `ProjectsPanel`. Device still mounts the paired identity list. Connect / Scan, the catalog, Diff, Stop, Resume, and Switch Model stay inside that dialog: `menuBody` is the only child render, and `sessionCatalog` mounts only when a session is open or the menu is expanded. A closed dialog is `display: none`. The open-session column keeps `VoiceInputBar` at the bottom. The field stays borderless. Press to speak stays a button whose name is the accessible name and whose icon is `aria-hidden`. The two `SessionsMenu` mounts are opposite sides of `showConversation`, so the shell test sees one Menu button.

Single responsibility holds at this boundary. `App` chooses pair, checking, or the paired main. `HomePage` picks the section header and which panel is on the page. `SessionsMenu` opens, names, and dismisses the dialog. `SessionsPanel` decides when the catalog sits in the dialog and when the closed page shows the sentence. Open-closed does not bite: section ids stay the closed `SessionsMenuSection` union, and session status stays the closed `SessionStatus` union. `statusLabel` is still the only word list. Liskov and interface segregation do not apply. There is no subtype. Every `SessionsMenu` prop is read. `onConversationChange`, `onSelectSection`, and `onOpenSessions` are optional and are read on the paths that pass them.

Dependency inversion holds. Start, stop, delete, rescan, and connect stay injected. `new RoamWSClient` stays inside the existing open-session effect. The shell tests fake `fetch` and `WebSocket` above that client. DRY and KISS hold for policy. Nav visibility is not a second rule: the primary nav is gone. The closed sentence is one condition, `showConversation || surface === "menu"`. The section-stamp reset in `HomePage` is the same render adjustment as before, not a second authz or status rule. Names stay Menu, Sessions, Projects, Device, Close, Connect / Scan, Diff, Stop, and Press to speak. Cyclomatic complexity is early returns in `openMenu`, `dismiss`, `chooseSection`, and `pointerOutside`. Stop and delete still set the contract sentence and clear the busy flag in `finally`. Unknown live `statusState` values are ignored. An unknown REST status still falls back to `paused_resumable` before the label, which is the existing closed-world default, not an empty catch.

Separation of concerns holds. Menu markup is in `SessionsMenu`. Drawer geometry stays in `sessions-menu.css`. HTTP stays in the API client. The workspace caller loads capabilities, projects, and sessions with `Promise.all` and does not block the closed page on that fetch: the sentence paints while `loading` is true, and "Loading workspace…" is inside the dialog catalog. No injection, unsanitized HTML, secret, or new write path. Session titles, section labels, the tailscale user, the device id, and errors are text nodes. The section ids are the const union, not a user-supplied URL. Testability holds. There is no new `Date.now()` and no `new Client()` on the closed page. Session rows are one server page. Socket frames still go to the virtualized `SessionStream`.

The dominant risk is a drive-by that puts the primary nav or a sidebar back, puts the start form or the session list on the closed page, or removes the sentence or the section `h1`. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 5 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — the section header is reported after paint
- File: `web/src/pages/SessionsPanel.tsx:176`, `web/src/pages/HomePage.tsx:48`
- Smell: `onConversationChange(activeSession !== null)` still runs in an effect. Choosing a row sets `activeSessionId` in the panel, so the first paint already drops the sentence and shows the open column. `HomePage` still has `sessionOpen` false on that paint, so the section `h1`, subtitle, Paired pill, and Connected-as line sit above the column until the effect. A section change away from Sessions still clears `sessionOpen` during render. The shell test flushes the effect before it asserts, so the steady state already matches the contract: one Menu button, no primary nav, and no sentence on the open session.
- Change: Not applied. Calling the parent setter from `showSession` would remove that frame. That is an observable paint change, and this pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — a click on the dialog box dismisses the only navigation
- File: `web/src/pages/SessionsMenu.tsx:106`, `web/src/pages/sessions-menu.css:1`
- Smell: `onDialogClick` dismisses when `event.target === event.currentTarget`. Backdrop clicks do target the dialog, which is the right light-dismiss signal, but so does a click on the dialog's own box. The drawer is that box (`top: 0; bottom: 0`), and the inner column does not fill it, so empty space inside the panel also closes the menu. `pointerOutside` already treats a point inside the border box as inside, and that check runs only in the legacy `closedBy` polyfill. This dialog is now the only way to Sessions, Projects, and Device.
- Change: Not applied. Tightening the click predicate would change dismiss behavior. It is not an authz or status invariant.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the catalog writes the menu close ref during render
- File: `web/src/pages/SessionsPanel.tsx:340`
- Smell: `sessionCatalog` assigns `menuCloseRef.current = close` while producing elements. Delete later calls that ref. A discarded render can store a close function the committed tree did not keep. The assignment is visible. It is not an authorization check, and the delete tests drive the committed tree. The closed page does not call `sessionCatalog` until the menu is expanded.
- Change: Not applied. Moving the write into an effect would change when delete closes the menu. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Naming — the empty catalog still says "Projects tab"
- File: `web/src/pages/SessionsPanel.tsx:355`
- Smell: With no projects, the dialog says "Add a project in the Projects tab before starting a coding agent session." The tab bar is gone. Projects is a row in this same dialog. The name does not hide a write or a status rule. The Projects panel has its own empty sentence and does not use this string.
- Change: Not applied. Replacing "tab" would change the empty-state copy. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — Device drops the workspace alert
- File: `web/src/pages/SessionsPanel.tsx:518`, `web/src/pages/HomePage.tsx:125`
- Smell: `surface` is `"menu"` for every section except Sessions, and the page alert renders only when `surface !== "menu"`. Projects still shows `workspace.error` from `ProjectsPanel`. Device does not. A failed capabilities, projects, or sessions load leaves the Device identity list looking ready. Opening the menu then takes the empty-projects branch, because that branch checks `projects.length === 0` and not `error`. The closed Sessions page still shows the alert above the sentence. The load failure is not an empty catch: `useWorkspaceData` still stores `formatApiError`.
- Change: Not applied. Showing the alert on Device, or teaching the catalog to prefer the error over "No projects yet", would change what those screens say. This pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited. The closed-menu tests were run from `web/` and passed.

`cd web && npx vitest run src/App.shell.test.tsx src/App.closed.test.tsx src/components/VoiceInputBar.row.test.tsx src/pages/HomePageWorkspace.test.tsx`

```
✓ src/components/VoiceInputBar.row.test.tsx (2 tests) 135ms
✓ src/App.shell.test.tsx (1 test) 438ms
✓ src/pages/HomePageWorkspace.test.tsx (3 tests) 490ms
✓ src/App.closed.test.tsx (3 tests) 537ms

 Test Files  4 passed (4)
      Tests  9 passed (9)
```

No test file was modified.

## Follow-ups
None for this gate. Do not add a navigation named Primary or a sidebar. Do not remove the section `h1`, the Menu button, or the sentence "Open the menu to start or continue a session." Do not put the start form or `SessionList` back on the closed page. Do not move Sessions, Projects, Device, the catalog, Connect / Scan, Diff, Stop, Resume, or Switch Model out of the Sessions dialog. Do not put a resting border on the composer or on Menu. Do not show the words Press to speak. Leave the post-paint header, the dialog-box dismiss, the render-time close ref, the "Projects tab" sentence, and the Device alert unless a later issue asks for that behavior.
