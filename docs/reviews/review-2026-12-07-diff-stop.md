# Code elevation — Diff and Stop

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/pages/SessionsPanel.tsx`, `web/src/components/DiffDrawer.tsx`, `internal/server/handlers_projects.go`, and their direct callers (`HomePage` passes `endSession`; `SessionStream` re-exports `DiffDrawer`; `MountHandlers` registers `getProjectDiff`). `formatApiError`, `VoiceInputBar`, `HandoffModal`, and tests were not edited.

## Summary
Reviewed the git gate, the status gate, and the one-sentence diff failure against all 13 dimensions. `showDiff` is `activeProject?.vcs_type === "git"`. Missing, empty, and `none` hide Diff. `sessionCanStop` is `running` or `waiting_permission`, and both the button and `DiffDrawer` use that pair of predicates. A failed `onEndSession` sets `Could not stop this session.` and does not change status, so the button stays. `endSession` copies `response.status` only after a resolved stop, which is how a successful stop becomes `paused_resumable` and drops the button. `PausedSessionHandoff` still passes `paused_resumable`, so Resume and Switch Model stay and the page does not mount a second Stop. `DiffDrawer` and `writeCouldNotReadDiff` both use `Could not read the project diff.` The drawer no longer calls `formatApiError`. `VoiceInputBar` is still the composer under the stream and was not edited.

Single responsibility holds for the new pieces. `sessionCanStop` only answers whether Stop is legal. `writeCouldNotReadDiff` only writes that one problem. The panel still owns which session is open. Open-closed does not bite: session status is the closed set already in `isSessionStatus`, and `vcs_type` is a stored string compared to `git`, not a variant interface that is already wrong. Liskov and interface segregation do not apply. There is no subtype. `DiffDrawer` reads `projectId`. Stop, start, rescan, and connect stay injected callbacks. Dependency inversion holds at the tested boundary. The panel test fakes `onEndSession`. The drawer test fakes `fetch`. `getProjectDiff` still uses the `vcs.VCS` port and `ReadCache`, which the server test drives with a real git driver on a non-repo.

DRY and KISS hold for policy. The sentence exists once on the client and once on the server. Those are the two sides of the contract, not one rule copied inside a module. The ink button utilities on Diff and Stop are the same presentational glue the site already repeats. Names match the gates. Cyclomatic complexity is the two predicates plus the existing files switch, which still ends in `never`. The drawer catches are not empty: each one sets the fixed sentence, and a project change drops the late result through `cancelled` or `projectRef`. Error encapsulation holds. `writeCouldNotReadDiff` is RFC 9457 problem+json with `INTERNAL_ERROR` and that detail. Store misses, a missing `stat` or `file` query, and an unconfigured store still use the existing `writeAPIError` or `writeBadRequest` paths. Separation of concerns holds. The button gates stay in the panel, parsing stays in the drawer, and git stays behind `Git.DiffFile` and `ReadCache.DiffStat`.

No injection, unsanitized HTML, secret, or new write path. The project id still goes through `rejectUnsafePathId` (`/^[A-Za-z0-9_-]+$/`) and `encodeURIComponent`. The file query is a `URLSearchParams` value, and `Git.DiffFile` passes it after `--`. File paths and hunks are text nodes. The route stays on the authenticated router. Testability holds. The gates are covered by the panel test, the alert by the chrome and failure tests, and the problem detail by `TestProjectDiffFailureUsesOneSentence`. There is no new `Date.now()` and no `new Client()`. The stat fetch paints `Loading diff` and does not block a route change. The file list is one `git diff --numstat` result, keyed by path, not an unbounded `ScrollView` map and not an N+1 query. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — Diff closes after the next session paints
- File: `web/src/pages/SessionsPanel.tsx:152`
- Smell: `setDiffOpen(false)` runs in an effect on `activeSessionId`. If Diff is open and the next session is also git, the first paint still has `diffOpen` and mounts `DiffDrawer` for the new `project_id`. That starts a stat fetch. The effect then closes it. `showDiff` already hides the drawer when the next project is not git.
- Change: Not applied. Resetting `diffOpen` during render would remove that frame and the extra fetch. That is an observable paint change. The contract tests open Diff only after the session is already current.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — an in-flight Stop is not tied to its session
- File: `web/src/pages/SessionsPanel.tsx:247`, `web/src/pages/SessionsPanel.tsx:119`
- Smell: `stopping` and `stopError` are one pair for the whole panel. `handleStopSession` posts the id captured at the click, which is the right session. If the user switches before that post settles, the next running session can show `Stopping…`, and a rejection can set `Could not stop this session.` there. `showSession` already clears an error that has settled.
- Change: Not applied. Ignoring the late result unless that session is still open would change the race. The frozen contract is the sentence and the button on the session that failed while it is still running or waiting.
- Status: deferred

## Tests
Production files were not edited.

`export PATH="/home/ash/.local/go/bin:$PATH" && go test -count=1 -timeout 120s -run 'TestProjectDiffFailureUsesOneSentence' ./internal/server/`

```
ok  	github.com/AliSaleemHasan/roam/internal/server	0.017s
```

`cd web && ./node_modules/.bin/vitest run src/pages/SessionsPanel.controls.test.tsx src/components/DiffDrawer.failure.test.tsx src/components/sessionControls.chrome.test.tsx`

```
✓ src/components/DiffDrawer.failure.test.tsx (1 test) 84ms
✓ src/components/sessionControls.chrome.test.tsx (4 tests) 201ms
✓ src/pages/SessionsPanel.controls.test.tsx (5 tests) 1249ms

 Test Files  3 passed (3)
      Tests  10 passed (10)
```

No test file was modified.

## Follow-ups
None. Do not show Diff unless `vcs_type` is `git`. Do not show Stop for `paused_resumable`, `completed`, or `failed`. Do not replace `Could not read the project diff.` or `Could not stop this session.` Do not call `formatApiError` from `DiffDrawer` or the panel Stop catch. Do not edit `VoiceInputBar`.
