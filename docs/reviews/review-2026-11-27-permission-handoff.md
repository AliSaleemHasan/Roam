# Code elevation — permission card and handoff modal

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `web/src/components/PermissionCard.tsx`, `web/src/components/HandoffModal.tsx`

## Summary
Reviewed the allow/deny card and the resume, stop, and handoff dialog against all 13 dimensions. LSP and ISP do not apply: there is no subtype hierarchy and no fat interface with dummy methods. Status is a discriminated union with an exhaustive switch. Session and permission ids go through `rejectUnsafePathId` before they are interpolated, so `/`, `?`, `#`, and `..` never reach a cookie-authenticated POST. Tool names, details, checkpoint text, and notes are rendered as text, not HTML. Colors and type use theme utilities only. There is no `any` and no `as`. The dialog stays a native `<dialog>` and calls `showModal()` when that method exists. Neither component is mounted in `App.tsx`. No MUST-FIX. The residual risk is local pending and selection state that outlives the request. Copied `isRecord` / `readRequiredString` / `errorMessage` helpers are three-line glue, not a second authz or money policy, so they were not extracted.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 5 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — the in-flight lock is not scoped to the ids that started it
- File: `web/src/components/PermissionCard.tsx:74`
- Smell: `decide`, `useEmptyPost`, and `submitHandoff` set `pendingRef` and clear it only in `catch`. A resolved allow, deny, stop, resume, or handoff stays disabled, which is what blocks a second click after success. The same ref is not reset when `permissionId` or `sessionId` later changes on that instance, so a reused card would refuse the next prompt. Current tests render one id and only click while the response is still pending.
- Change: Not applied. Key the lock to those ids when a parent reuses the instance. Do not re-enable the same prompt after a successful decision.
- Status: deferred

### [NICE-TO-HAVE] KISS — the first handoff response shadows later props
- File: `web/src/components/HandoffModal.tsx:503`
- Smell: `selection` is applied from the handoff body and then always wins over `activeAgent` / `activeModel`. A later prop update, or another `sessionId` on the same instance, keeps the old badges. Tests only check the badges from the first 202.
- Change: Not applied. Drop the override when `sessionId` changes, and prefer props when they already carry a newer server snapshot.
- Status: deferred

### [NICE-TO-HAVE] KISS — Handoff is started from both click and submit
- File: `web/src/components/HandoffModal.tsx:413`
- Smell: The Handoff control is `type="submit"` and its `onClick` also calls `submitHandoff`. The form `onSubmit` calls it again. `pendingRef` is set before the `await`, so the second call returns and does not POST twice.
- Change: Not applied. Keep the form handler and drop the button `onClick`.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — a `showModal` failure is discarded
- File: `web/src/components/HandoffModal.tsx:150`
- Smell: `openDialog` catches every exception from `showModal` and then sets `dialog.open`. That still opens the dialog, and it does not mark a POST successful. In this jsdom, `HTMLDialogElement.showModal` is missing, so the tested path is the `typeof === "function"` miss, not the `catch`. Browsers that implement `showModal` use it.
- Change: Not applied. Keep the native dialog and `showModal()` when the method exists. Do not replace it with a div or a focus-trap dependency.
- Status: deferred

### [NICE-TO-HAVE] Dependency inversion — the cards call `apiPost` directly
- File: `web/src/components/PermissionCard.tsx:2`
- Smell: Both components import the concrete `apiPost` helper. Unit tests already fake `globalThis.fetch`, so the branching is testable without a port.
- Change: Not applied. Injecting a poster would only add a seam.
- Status: deferred

## Tests
`cd web && npm test && npm run typecheck` on the unchanged production tree.

Last run: Vitest `Test Files  8 passed (8)`, `Tests  18 passed (18)`; `tsc --noEmit` exited 0.

No production edit, so there was no second run. A throwaway jsdom check (not committed) showed `dialog.showModal` is `undefined` here; opening still uses `showModal` when that function exists.

## Follow-ups
None. Resume, stop, and handoff stay on the planned `/api/v1/sessions/:id/...` paths. Wiring these components into the session stream belongs to a later issue; they stay unmounted in `App.tsx`.
