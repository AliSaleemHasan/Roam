# Code elevation — web realtime client and session switcher

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `web/src/realtime/wsClient.ts`, `web/src/store/useRoamStore.ts`, `web/src/components/ProjectSwitcher.tsx`, `web/src/components/SessionList.tsx`

## Summary
Reviewed the WebSocket reconnect client, the optimistic prompt store, and the mobile project/session switcher against all 13 dimensions. LSP and ISP do not apply: there is no subtype hierarchy and no fat interface with dummy methods. Socket and HTTP payloads stay `unknown` until field checks, status is rendered as text, project switching stays a `tablist`, and colors come from theme tokens. The dominant defect was the prompt store treating a caller-supplied session id as a URL path and then losing track of which optimistic row belonged to which POST.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Security anti-patterns — session id concatenated into the input path
- File: `web/src/store/useRoamStore.ts:50`
- Smell: `sendPrompt` built `` `/api/v1/sessions/${input.sessionId}/input` `` from the caller-supplied id. A value containing `/`, `?`, `#`, or `..` retargets the cookie-authenticated POST.
- Change: `sessionInputPath` accepts only a single `[A-Za-z0-9_-]+` token and throws `Invalid session id` before any optimistic update or `fetch`. The public `sendPrompt` signature is unchanged.
- Status: applied (`5f413bf129d9d4b678076d41f33fcfb6942c0a30`)

### [MUST-FIX] Error encapsulation — failed or overlapping prompts updated the wrong row
- File: `web/src/store/useRoamStore.ts:72`
- Smell: The pending row was chosen by session id plus text. A rejected POST left that row pending, so `prompts` still looked in flight, and two identical texts could accept the wrong `accepted_event_id`.
- Change: Each send keeps a private request id. That row becomes `accepted` on success and is removed if the POST throws; the error is rethrown. `OptimisticPrompt` is unchanged (`pending` | `accepted`).
- Status: applied (`ad3be8df014b32e5a30e235d2ab3e9f741a535f8`)

### [NICE-TO-HAVE] Testability — reconnect loop cannot be stopped
- File: `web/src/realtime/wsClient.ts:155`
- Smell: `RoamWSClient` schedules `setTimeout` reconnects and owns a `WebSocket`, but nothing clears them when the caller is done. Tests already stub `WebSocket` and timers at the global boundary, so this does not make the branching logic untestable.
- Change: Not applied. Add a `close()` that clears the timer and ignores later `onclose` when a screen starts owning the client.
- Status: deferred

### [NICE-TO-HAVE] Performance & data access — applied event ids grow without a bound
- File: `web/src/realtime/wsClient.ts:160`
- Smell: `appliedIds` retains every applied event id for the life of the client. It is a dedup set, not a stale query cache: `id <= lastEventId` alone would also drop a same-socket event older than the high-water mark.
- Change: Not applied. Revisit only if a session's id set becomes a measured memory problem. The virtualized event stream stays with issue-031.
- Status: deferred

### [NICE-TO-HAVE] KISS — active project is captured once from props
- File: `web/src/components/SessionList.tsx:45`
- Smell: `activeProjectId` is seeded from `projects[0]` in the `useState` initializer. A later non-empty `projects` array leaves every tab unselected until a click. Current tests pass the list on the first render.
- Change: Not applied. Derive the active id from the current `projects` when the remembered id is absent.
- Status: deferred

### [NICE-TO-HAVE] Dependency inversion — prompt store calls `apiPost` directly
- File: `web/src/store/useRoamStore.ts:2`
- Smell: `useRoamStore` imports the concrete `apiPost` helper. The unit test already fakes `fetch`, so the hook is testable without a port.
- Change: Not applied. Injecting a poster would only add a seam.
- Status: deferred

## Tests
`cd web && npm test && npm run typecheck` after each production edit.

Last run: Vitest `Test Files  5 passed (5)`, `Tests  11 passed (11)`; `tsc --noEmit` exited 0.

A throwaway check (not committed) also confirmed an unsafe session id throws before `fetch`, and that a failed POST removes only that prompt while an overlapping identical text still reconciles to its own `accepted_event_id`.

## Follow-ups
`ProjectSwitcher` is click-activated. Arrow-key roving tabindex is an accessibility follow-up, not a SOLID or security defect, and the tests only require `tablist` / `aria-selected`.

issue-031 owns the virtualized event stream. The session thread list is a short per-project card list, not an unbounded stream, so it was not virtualized here.
