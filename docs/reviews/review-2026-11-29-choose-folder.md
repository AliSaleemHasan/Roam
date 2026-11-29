# Code elevation — choose-folder sentence

- Date: 2026-11-29
- Mode: auto-apply
- Scope: empty-root sentence in `web/src/pages/ProjectsPanel.tsx` after `d9236a1` (commit `93278fd`)

## Summary
Reviewed the only production change after `d9236a1`: the empty-root paragraph in `ProjectsPanel`. It was "Run `roam init` in the folder that should hold projects." It is now "Run `roam init` and choose the folder that should hold projects." That is the sentence the issue requires. It names `roam init` and `choose`. It does not say to run the command in the current directory, in this directory, or in the folder. Liskov and interface segregation do not apply: there is no subtype and no interface. Open-closed does not apply: one static sentence, not a switch over variants. Dependency inversion does not apply: the text is not a client or SDK call. Single responsibility holds: the paragraph is copy. `handleSubmit` and `isPathInsideShownRoot` are unchanged, including the early return when `workspaceRoots` is empty. The string is not a policy duplicated from the path check. The visible words are not a lying name. No new branch, no new error path, and no swallowed error. The `<code>` child is the literal `roam init`, not HTML built from a path or a root. No secret, no new write path, and no URL. `ProjectsPanelChooseFolder.test.tsx` already locks `roam init`, `choose`, and the absence of `current directory`. The paragraph was already gated on `workspaceRoots.length === 0`; this diff adds no fetch and no list. A different phrasing of the same instruction would be a wording preference, not a defect. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings

None. The empty-root sentence does not tell the user to run the command in the current directory.

## Tests
No production file was edited, so `npm test -- src/pages/ProjectsPanelChooseFolder.test.tsx src/pages/ProjectsPanelPath.test.tsx` was not re-run. The locked sentence case stays in `web/src/pages/ProjectsPanelChooseFolder.test.tsx`. That file was not modified. `web/src/pages/ProjectsPanelPath.test.tsx` was not modified.

## Follow-ups
None. The path check staying a prefix compare is outside this sentence diff.
