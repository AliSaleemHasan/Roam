---
id: issue-103
title: Hide Diff and Stop until they apply
parent: null
branch: issue/issue-103
deps: [issue-101]
source_tasks: [task-006]
domain: ui
---

# issue-103: Hide Diff and Stop until they apply

## Intent

Diff is shown for every open session, and a folder that is not a git repo dumps `git` stderr into the alert. Stop stays on screen after the session is paused. Show each button only when it can do something, and keep the diff failure to one sentence.

## Inputs

- The session column from issue-101. Stop and Diff are the buttons in `SessionsPanel.tsx`. `HandoffModal` has its own Stop for a running handoff and must not leave the page with two Stop buttons.
- `ProjectRecord.vcs_type` in `web/src/types/workspace.ts`. The session's project is already in the panel's project list.
- `DiffDrawer.tsx` uses `formatApiError`, which prints `problem.detail`. The chrome test expects the alert text `Could not read the project diff.` and the region name `Project diff`.
- `getProjectDiff` and `writeAPIError` in `internal/server/handlers_projects.go`. `writeAPIError` copies `err.Error()` into the detail.
- The harness clicks Diff on `demo-repo` and expects `No changed files` or `additions`, then clicks Stop while the session is running.

## Outputs

- Diff is rendered only when the active session's project has `vcs_type === "git"`. Missing, empty, and `none` hide it. A git repo with no GitHub remote still shows it.
- Stop is rendered only when the displayed status is `running` or `waiting_permission`. After a successful stop the status is `paused_resumable` and the button is gone. A failed stop leaves the button and shows `Could not stop this session.`
- DiffDrawer always shows `Could not read the project diff.` on failure and never the raw detail. The server diff problem uses that same sentence instead of the git stderr.
- Resume and Switch Model stay on a paused session. `formatApiError` is not changed.

## Sub-tasks

1. Gate the two buttons on status and `vcs_type`, and keep a single Stop on the session page.
2. Make DiffDrawer and `getProjectDiff` use the one-sentence failure.
3. Extend the panel test: a non-git project has no Diff button, a git project still opens the region, and a paused session has no Stop.

## Acceptance criteria

- [ ] A project with `vcs_type` `git` shows Diff, and a project with no `vcs_type` does not. Evidence: the updated `SessionsPanel.controls.test.tsx`.
- [ ] A `paused_resumable` session has no Stop button, and a `running` session has one. Evidence: the same test.
- [ ] A diff HTTP failure renders an alert whose text is exactly `Could not read the project diff.` Evidence: `sessionControls.chrome.test.tsx` without an edit, plus a fixture whose detail is a long `command failed: git` string.
- [ ] The harness Diff click on `demo-repo` still sees a stat, and the `plain-notes` session start still has no alert. Evidence: `control-roam.sh ui -- all`.

## Test strategy

Run the Sessions panel and chrome Vitest files from `web/`, and `control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/diff-sentence/go-test.txt" -- -count=1 ./internal/server/...` for the short diff problem. Then the UI harness with a new run id after `make build-pwa`. If the harness still waits for the raw string `paused_resumable`, change that wait to the visible word Paused. Connected neighbor: the Projects screen still shows `vcs_type`. Do not edit `formatApiError` or the frozen Go startup tests.
