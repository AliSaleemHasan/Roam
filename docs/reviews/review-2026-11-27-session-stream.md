# Code elevation — rich blocks, session stream, and diff drawer

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `web/src/components/RichBlockCard.tsx`, `web/src/components/SessionStream.tsx`, `web/src/components/DiffDrawer.tsx`

## Summary
Reviewed the rich-block card, the virtualized session stream, and the on-demand diff drawer against all 13 dimensions. LSP and ISP do not apply: there is no subtype hierarchy and no fat interface with dummy methods. Block kind and copy status are exhaustive discriminated unions. Event text, markdown, code, and hunks are rendered as text, not HTML. The stream window uses `@tanstack/react-virtual` (`anchorTo: "end"`, `followOnAppend`) so new rows stick only while the reader is already at the end; the first paint stays at offset 0, which is what the frozen window test counts. Copy uses `navigator.clipboard.writeText`, keeps focus on the same button, and shows a failed write on that button. The dominant defect was the diff URL treating `encodeURIComponent` as a path allowlist.

## Counts
- MUST-FIX found / applied: 1 / 1
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Security anti-patterns — project id concatenated into the diff path
- File: `web/src/components/DiffDrawer.tsx:92`
- Smell: `projectDiffPath` interpolated `projectId` into `/api/v1/projects/${id}/diff` after `encodeURIComponent`. That helper does not encode `.` or `..`, and the browser then normalizes those segments: `..` becomes `GET /api/v1/diff` and `.` becomes `GET /api/v1/projects/diff`, still with the device cookie.
- Change: The id must match a single `[A-Za-z0-9_-]+` token or the helper throws `Invalid project id` before `apiGet`. The stat effect and `loadFile` surface that message and do not fetch. `DiffDrawerProps` is unchanged. A valid id such as `proj_alpha` still requests `/api/v1/projects/proj_alpha/diff`.
- Status: applied (`db90d58e2db3081c01fb813466eb4caf21709472`)

### [NICE-TO-HAVE] Error encapsulation — a hunk response is matched only by project id
- File: `web/src/components/DiffDrawer.tsx:205`
- Smell: In-flight hunk loads ignore a response when `projectRef` differs, but not when the id changes away and back (`A` → `B` → `A`) before the first request settles. The late body can fill the new visit's cache. The stat request already uses a per-effect `cancelled` flag. This does not mis-file a hunk under a different path.
- Change: Not applied. Gate hunk writes on a generation incremented in the project effect.
- Status: deferred

### [NICE-TO-HAVE] Performance & data access — diff stat is an uncached effect fetch
- File: `web/src/components/DiffDrawer.tsx:166`
- Smell: The drawer loads `?stat=1` with `useEffect` and `apiGet`. It paints the loading shell immediately and is not mounted on a navigation route, so the fetch does not block a transition. The unit test already fakes `fetch`.
- Change: Not applied. A server-state cache would be a new dependency; TanStack Query stays out of this module.
- Status: deferred

### [NICE-TO-HAVE] Performance & data access — changed files render in one list
- File: `web/src/components/DiffDrawer.tsx:266`
- Smell: A ready diff maps every returned file into the document. That is one project snapshot, not an unbounded session stream inside a scroll view. The session stream is already windowed; a second virtualizer would fight the frozen mounted-row test.
- Change: Not applied. Revisit only if a single diff's file list becomes a measured hitch.
- Status: deferred

### [NICE-TO-HAVE] Dependency inversion — the drawer calls `apiGet` directly
- File: `web/src/components/DiffDrawer.tsx:2`
- Smell: `DiffDrawer` imports the concrete `apiGet` helper. The unit test fakes `globalThis.fetch`, so the branching is testable without a port.
- Change: Not applied. Injecting a getter would only add a seam.
- Status: deferred

## Tests
`cd web && npm test && npm run typecheck` after the production edit.

Last run: Vitest `Test Files  6 passed (6)`, `Tests  14 passed (14)`; `tsc --noEmit` exited 0.

A throwaway check (not committed) rendered `DiffDrawer` for `..`, `.`, `../x`, `foo/bar`, and empty: each showed `Invalid project id` and did not call `fetch`. `proj_alpha` still issued one `GET` whose URL contained `/api/v1/projects/proj_alpha/diff?stat=1`.

## Follow-ups
None. Copy stays on `navigator.clipboard.writeText` (no `document.execCommand`), a failed write is the button label `Copy failed`, and focus is left on that button. Rich blocks stay unmounted in `App.tsx`. Colors and type use theme utilities only.
