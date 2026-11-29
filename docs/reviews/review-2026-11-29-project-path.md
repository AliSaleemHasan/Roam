# Code elevation — project path form

- Date: 2026-11-29
- Mode: auto-apply
- Scope: `web/src/pages/ProjectsPanel.tsx` (production diff `9e0b440..HEAD`, commit `dbc6e5e`)

## Summary
Reviewed the 22 lines added after `9e0b440`. Liskov and interface segregation do not apply: there is no subtype and no interface. Open-closed does not apply: one form, not a switch over variants. Dependency inversion is not a blocker: `onAddProject` stays a prop, and `ProjectsPanelPath.test.tsx` renders the panel without the HTTP client. Single responsibility holds: `isPathInsideShownRoot` only compares two strings, and `handleSubmit` still validates then calls the existing callback. The empty-root branch returns before `onAddProject` and does not discard an API failure. The new copy is static text, not HTML built from the path. No secret, no new write path, and no URL built by concatenating the path. `POST` still goes through `onAddProject`, and `ValidateWorkspacePath` in `internal/config/paths.go` remains the containment check. The projects list was already bounded by the loaded page. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — the form prefix is not the server containment rule
- File: `web/src/pages/ProjectsPanel.tsx:27`
- Smell: `isPathInsideShownRoot` is true only when the trimmed path equals a shown root or starts with that root plus `/`. That rejects the sibling `/home/dev/code-extra`, which the test locks, and it does not concatenate the path into a command or URL. It is also not the write check. `/home/dev/code/../../tmp/notes` still starts with `/home/dev/code/`, so the form posts and then shows the server detail. That fallback is what the issue keeps. The same predicate rejects every child of a shown root `/`, because `"/child".startsWith("//")` is false, and it rejects children when a shown root has a trailing slash. `roam init` stores `filepath.Abs`, which is `/` only for the filesystem root and otherwise has no trailing slash. An empty root string is skipped by `ValidateWorkspacePath` and would match every absolute path here. Capabilities do not emit that.
- Change: Not applied. Cleaning `.` and `..` in the browser would still disagree with symlink resolution on the daemon. A second canonicalizer in the form would copy the server policy, not remove injection.
- Status: deferred

## Tests
No production file was edited, so `npm test -- src/pages/ProjectsPanelPath.test.tsx src/pages/HomePageWorkspace.test.tsx` was not re-run. The locked form cases stay in `web/src/pages/ProjectsPanelPath.test.tsx`. That file was not modified.

## Follow-ups
- Rejecting a lexical `..` escape on the phone, without posting, is a product choice. The daemon check in `internal/config/paths.go` already canonicalizes `.`, `..`, and symlinks. That does not belong in this form diff.
