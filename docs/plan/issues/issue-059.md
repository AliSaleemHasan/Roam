---
id: issue-059
title: Tell the phone the user chooses the folder
parent: null
branch: issue/issue-059
deps: [issue-056, issue-057]
source_tasks: [task-003]
domain: ui
---

# issue-059: Tell the phone the user chooses the folder

## Intent

When no workspace root is configured, the phone tells the user to run `roam init` in a folder. That reads as "use the current directory". The sentence must say to run `roam init` and choose the folder that should hold projects. Behavior of the path check stays.

## Inputs

- `web/src/pages/ProjectsPanel.tsx`
- issue-056's empty-root message
- issue-057's command name `roam init`

## Outputs

- The empty-root paragraph says the user chooses the folder.
- Submit behavior is unchanged.

## Sub-tasks

1. Add a web test that the empty-root text includes `roam init` and `choose`.
2. Change that sentence. Do not change the path check.

## Acceptance criteria

- [ ] An empty root list shows `roam init` and the word `choose`.
- [ ] It does not say to run the command in the current directory.
- [ ] A path outside a shown root still does not submit.
- [ ] A path inside a shown root still submits.

## Test strategy

New test under `web/src`, or an added case only if `web/src/pages/ProjectsPanelPath.test.tsx` is not frozen. Prefer a new file. Run the projects form tests. No live daemon.
