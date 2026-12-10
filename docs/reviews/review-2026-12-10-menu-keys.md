# Code elevation — menu project and device keys

- Date: 2026-12-10
- Mode: auto-apply
- Scope: commit `85736a6b4823925e5a402aed5f46213d467e8808` — `web/src/pages/SessionsMenu.tsx`. Callers and ports read only: `web/src/pages/SessionsPanel.tsx` (`leaveForSection` is the only production `onSelectSection`), `web/src/pages/HomePage.tsx` (section union, heading focus, `ProjectsPanel` when the section is `projects`), `web/src/App.tsx` and `web/src/useAppSession.ts` (`selectSection` writes `/projects` or `/device`), and `web/src/pages/ProjectsPanel.tsx` (the existing New project form). Tests were not edited.

## Summary
Reviewed the menu keys against all 13 dimensions. The only change in this commit is the Create project button. It calls `chooseSection("projects")`, the same dismiss-then-callback Device already uses for `"device"`. `chooseSection` closes the Sessions dialog and then calls `onSelectSection`. `SessionsPanel` points that callback at `leaveForSection`, which clears the open session and forwards the section. `HomePage` renders `ProjectsPanel` for `projects` and the device definition list for `device`, and its heading effect moves focus to the section heading. `useAppSession` maps those ids to `/projects` and `/device`. The New project heading stays on `ProjectsPanel`. This file does not post a project.

The footer is still three keys: Create or update session, Create project, and Device. Create or update session still dismisses and calls `onCreateSession`, which opens the existing create dialog outside this menu. There is no Settings key and no Sessions or Projects section button. Diff and Stop are not in this file.

Single responsibility holds. `SessionsMenu` opens, names, and dismisses the dialog and renders the footer keys. The catalog, the create dialog, and the project form stay with their owners. Open-closed does not bite: section ids stay the closed `SessionsMenuSection` union, and the new click is not a switch over every section. Liskov does not apply. There is no subtype. Interface segregation holds. `SessionsMenuApi` is only `close`. Every prop is read. `onSelectSection` and `onCreateSession` are optional and no-op only when a caller omits them. The panel does not omit them. Dependency inversion holds. The menu does not import a client or a store. Creating a project stays `onAddProject` inside `ProjectsPanel`.

DRY holds for policy. Both destination keys share `chooseSection`. The create key keeps its own callback because it opens a dialog, not a section. The class strings are presentational glue, not a second navigation rule. Naming matches the locked keys. Create project is the key that shows the Projects page, including New project. It is not a direct create. Cyclomatic complexity is the early returns in `openMenu`, `dismiss`, and the create-key guard. No new branch is unreachable, and none swallows a failure. `showModal` still runs only when the dialog is closed. Error encapsulation is unchanged. This file has no catch and no alert. Separation holds. Menu markup stays here. The project form stays in `ProjectsPanel`.

No injection, unsanitized HTML, secret, or new write path. The icon paths and the key labels are static. Section ids are the const union, not a user-supplied URL. Children are React nodes. Testability holds at the shell boundary. Nothing here reads `Date.now()` or calls `new Client()`. The click does not fetch and does not block the section change on network. Session rows rendered as children stay the page the list already loaded. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — dismiss writes the closed state twice
- File: `web/src/pages/SessionsMenu.tsx:45`, `web/src/pages/SessionsMenu.tsx:111`
- Smell: Create project now calls `chooseSection`, which calls `dismiss`. `dialog.close()` fires `close` before `dismiss` returns. `onClose` already sets `expanded` to false and calls `onExpandedChange(false)`. `dismiss` then does both again. Device already used this path. The only production listener is `setMenuExpanded`, which ignores the same value. Escape goes through `onClose` once and does not call `dismiss`.
- Change: Not applied. Leaving the closed write only in `onClose` would be the same end state. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] KISS — the dialog key does not choose among dialogs
- File: `web/src/pages/SessionsMenu.tsx:105`
- Smell: `key="sessions-dialog"` is a constant on the only dialog in this component. React never uses it to preserve or reset state across a list. It does not remount the dialog when Create project or Device runs, and it does not change dismiss or focus.
- Change: Not applied. Removing the key would not change behavior. This pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited. No test file was edited. The Vitest gate and `frozen_tests.py` were not run, because this pass made no production commit.

## Follow-ups
None that need a plan. Keep Create project on `chooseSection("projects")` and Device on `chooseSection("device")`. Do not add a Settings key. Do not move Diff, Stop, or the create dialog. Do not turn Create project into a post from this menu. Leave the double close write and the constant dialog key unless a later change needs that code.
