# Code elevation — full-page menu

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/pages/SessionsMenu.tsx`, `web/src/pages/sessions-menu.css`. Callers read only for interfaces: `SessionsPanel` is the only production `SessionsMenu` caller and passes `leaveForSection`, `setMenuExpanded`, and, on an open session, the inert `sr-only` row targets. `HomePage` only imports the section union. Tests were not edited.

## Summary
Reviewed the viewport-sized Sessions dialog against all 13 dimensions. `SessionsMenu` is still one native `<dialog aria-label="Sessions">` opened with `showModal()`. The stylesheet sizes that box to `100dvw` and `100dvh`, with `inset: 0`, `margin: 0`, `max-width: none`, `max-height: none`, and `border: 0`. The `min(20rem, …)` width and the right border are gone. There is no rail, no tab bar, and no second navigation. The trigger is still the borderless button named Menu.

Close calls `dismiss`, which calls `dialog.close()`. Escape and the platform back gesture are a close request: `closedby="closerequest"` allows that request and refuses light dismiss. A modal dialog with no `closedby` value already behaves as `closerequest`, so a browser that does not know the attribute still closes from Escape and does not close from a click. Choosing Sessions, Projects, or Device calls `dismiss` and then `onSelectSection`. The dialog has no click handler, and the pointer-outside polyfill is gone. A click on the dialog element, including the empty area below the column, does not dismiss it. The full-page test clicks that element and expects it to stay open, then clicks Close.

Single responsibility holds. This component opens, names, and dismisses the dialog and renders the three destinations. The catalog, Connect / Scan, Diff, Stop, Resume, and Switch Model stay in the children render, which `SessionsPanel` still owns. Open-closed does not bite: section ids stay the closed `SessionsMenuSection` union. There is no switch over session status here. Liskov and interface segregation do not apply. There is no subtype. `SessionsMenuApi` is only `close`. Every prop is read. `onSelectSection` and `onExpandedChange` are optional and are called on the paths that pass them. Dependency inversion holds. The menu does not import a client or a store. Start, stop, delete, rescan, and connect stay injected in the panel.

DRY and KISS hold for policy. Dismiss is one rule: Close, Escape, a destination, or `close()` from a child. A surface click is not a second rule. The three class strings are presentational glue, not a copied authz or status check. Names stay Menu, Sessions, Projects, Device, and Close. The icon is `aria-hidden`. Cyclomatic complexity is early returns in `openMenu` and `dismiss`. Nothing is caught and dropped. `showModal` is called only when `dialog.open` is false, so an already-open dialog does not throw `InvalidStateError` and then skip the expanded update.

Separation of concerns holds. Menu markup is in `SessionsMenu`. Viewport geometry, the trigger border, and `overscroll-behavior: contain` are in `sessions-menu.css`. Scroll containment for every modal dialog stays in `tokens.css`, which sets the same `overscroll-behavior` on `dialog:modal`. The entry motion is a `transform` only under `prefers-reduced-motion: no-preference`, and reduced motion is opacity, both through `@starting-style`. No injection, secret, new write path, or unsanitized HTML. The icon paths are static. Section labels are the const union, not a user-supplied URL. Children are React nodes. Testability holds. There is no `Date.now()` and no `new Client()`. The dialog tests stub `showModal` and `close` on `HTMLDialogElement.prototype`. The three destinations are a fixed map, not an unbounded list. This file does not fetch. Session rows rendered as children are still one server page (`defaultPageLimit` 50, `maxPageLimit` 500).

The dominant risk is a drive-by that restores the drawer width, the right border, `closedby="any"`, or a click on the dialog box that calls `dismiss`, or that adds a rail or a tab bar. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — dismiss writes the closed state twice
- File: `web/src/pages/SessionsMenu.tsx:49`, `web/src/pages/SessionsMenu.tsx:115`
- Smell: `dialog.close()` fires `close` before `dismiss` returns. The HTML `close()` steps and the menu test's `close` stub both dispatch that event synchronously. `onClose` already sets `expanded` to false and calls `onExpandedChange(false)`. `dismiss` then does both again. The only production caller is `setMenuExpanded`, which ignores the same value, so the closed page does not flip twice. Escape goes through `onClose` once and does not call `dismiss`. A surface click calls neither.
- Change: Not applied. Leaving the closed write only in `onClose` would be the same end state. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] KISS — the dialog key does not choose among dialogs
- File: `web/src/pages/SessionsMenu.tsx:109`
- Smell: `key="sessions-dialog"` is a constant on the only dialog in this component. React never uses it to preserve or reset state across a list. It does not remount the dialog on open or close, and it does not change focus, dismiss, or the viewport box.
- Change: Not applied. Removing the key would not change behavior. This pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited. The full-page menu tests were run from `web/` and passed.

`cd web && npx vitest run src/pages/SessionsMenu.fullpage.test.tsx src/pages/SessionsPanel.menu.test.tsx`

```
✓ src/pages/SessionsMenu.fullpage.test.tsx (2 tests) 118ms
✓ src/pages/SessionsPanel.menu.test.tsx (1 test) 273ms

 Test Files  2 passed (2)
      Tests  3 passed (3)
```

No test file was modified.

## Follow-ups
None for this gate. Do not add a rail, a tab bar, or a second navigation. Do not restore the `20rem` width, the right border, `closedby="any"`, the dialog click handler, or the pointer-outside polyfill. A click on the dialog surface must keep it open. Close, Escape, and a destination stay the dismiss paths. Do not replace the native dialog with a route. Leave the double close write and the constant dialog key unless a later change needs that code.
