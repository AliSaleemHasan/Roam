# Code elevation — pair, projects, and device

- Date: 2026-12-07
- Mode: auto-apply
- Scope: production diff after `94f77631e36b1e0891d9a5ee5ee6fd6b1c080936` in `web/src/pages/PairPage.tsx`, `web/src/pages/ProjectsPanel.tsx`, and `web/src/pages/HomePage.tsx` (commit `13a3601`). Interfaces only: `usePairDevice` (`state`, `retry`, `submitCode`), `ProjectsPanel` props (`workspaceRoots`, `projects`, `loading`, `error`, `onAddProject`), and `HomePage` props (`section`, `device`, `pairedAt`). `useWorkspaceData` and `SessionsPanel` were not edited. Tests were not edited.

## Summary
Reviewed the restyle against all 13 dimensions. The diff changes class names and the device badge branch. Handlers, alert sentences, and `role="alert"` stay.

Single responsibility holds. `PairPage` renders the pair states. `ProjectsPanel` lists roots and projects and submits the existing create request. `HomePage` picks a section header and one body. The device definition list is not a second persistence path. Open-closed does not bite: the pair switch is exhaustive over `PairState`, and the home branch is the three `ShellSection` values. No new variant was added. Liskov and interface segregation do not apply: there is no subtype, and every prop on these three components is read. Dependency inversion holds at the tested boundary. `PairPage` and `HomePage` do not import the HTTP client. `ProjectsPanel` imports `ApiError` only to tell a missing directory from other failures, and the panel tests pass that error in through `onAddProject`. DRY and KISS hold for policy. The path rule stays in `isPathInsideShownRoot` once. The repeated ink-button utilities are presentational glue, not an authorization rule, and no wrapper was added. Names stay "Pair device", "Retry pairing", "Add project", "Create folder & add project", and "Cancel". Cyclomatic complexity is the existing submit guards plus one `section === "device"` check. Empty fields, no roots, and a path outside a shown root each set a visible sentence or return before the request. None of those paths is unreachable. The catch writes `submitError` or `missingDirPrompt` instead of swallowing the error. Error encapsulation holds: pair errors still show title, detail, code, and request id from the typed problem, and project failures still prefer `problem.detail`. Separation of concerns holds: markup is in these files; pairing and workspace IO stay in the hooks. No injection, unsanitized HTML, secret, new write path, or user-supplied fetch URL. Project names, paths, and alert text are text nodes. The path check still requires an exact root or a `root/` prefix, which the existing path test covers. The chrome test renders all three screens, and the pair and project tests still submit through the same handlers. There is no `Date.now()` or `new Client()` in the diff. These files do not add a `useEffect` plus `fetch`. `HomePage` still calls `useWorkspaceData`, which already loads capabilities, projects, and sessions in one `Promise.all`. The project and root lists are the caller's arrays, with stable keys, and are not an unbounded scroll. The device fields render from props.

The dominant risk is a drive-by edit that drops a token the frozen chrome test locks (`min-h-11`, `rounded`, `border`, `bg-fg`, `text-canvas`) or puts back `uppercase`, `bg-accent`, `rounded-2xl`, or a success or danger wash on the device render. That was not done. The paired wash that remains when `section !== "device"` is the sessions and projects header. This issue does not restyle that header, and the wash was not removed. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — ink button class is copied onto each primary action
- File: `web/src/pages/PairPage.tsx:114`, `web/src/pages/PairPage.tsx:152`, `web/src/pages/ProjectsPanel.tsx:247`, `web/src/pages/ProjectsPanel.tsx:323`
- Smell: Pair, retry, create-folder, and add-project repeat the same site button utilities.
- Change: Not applied. The repetition is glue. A shared button would not remove a side effect, and the chrome test locks those tokens on the rendered buttons.
- Status: deferred

## Tests
Production files were not edited.

`cd web && ./node_modules/.bin/vitest run src/pages/pairProjectsDevice.chrome.test.tsx src/pages/PairPage.test.tsx src/pages/pairRecovery.test.tsx src/pages/ProjectsPanelPath.test.tsx src/pages/ProjectsPanelMissingDir.test.tsx src/pages/ProjectsPanelChooseFolder.test.tsx`

```
✓ src/pages/PairPage.test.tsx (4 tests) 162ms
✓ src/pages/ProjectsPanelPath.test.tsx (5 tests) 238ms
✓ src/pages/ProjectsPanelMissingDir.test.tsx (3 tests) 269ms
✓ src/pages/pairProjectsDevice.chrome.test.tsx (3 tests) 217ms
✓ src/pages/pairRecovery.test.tsx (4 tests) 292ms
✓ src/pages/ProjectsPanelChooseFolder.test.tsx (1 test) 27ms

Test Files  6 passed (6)
     Tests  20 passed (20)
```

No test file was modified. The full `web` suite was not re-run.

## Follow-ups
None. Do not strip `min-h-11`, `rounded`, `border`, `bg-fg`, or `text-canvas` from the pair and project buttons, and do not put `uppercase`, `bg-accent`, `rounded-2xl`, or a success or danger wash back on the device render. The success wash when `section !== "device"` belongs to the sessions and projects header and is outside this issue.
