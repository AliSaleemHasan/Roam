---
id: issue-056
title: Block an invalid project path on the phone
parent: null
branch: issue/issue-056
deps: [issue-054]
source_tasks: [task-003]
domain: ui
---

# issue-056: Block an invalid project path on the phone

## Intent

The phone submits any non-empty path and then shows the server error. When no workspace root is configured, the form must explain `roam init` and must not call the API. When roots are shown, a path that is not inside one of them must be rejected on the form. The server check stays.

## Inputs

- `web/src/pages/ProjectsPanel.tsx`
- `GET /api/v1/capabilities` field `workspace_roots`
- issue-054's command name `roam init`

## Outputs

- An empty root list shows `roam init` and does not post.
- A path outside every shown root does not post and names the roots on the screen.
- A path inside a shown root still posts, including the existing `init_git` field.

## Sub-tasks

1. Add a web test for the empty list and for a path outside the shown roots.
2. Teach the form to stop those submits and to keep the valid submit.

## Acceptance criteria

- [ ] Empty `workspace_roots` renders `roam init` and does not call `createProject`.
- [ ] A path that is not equal to a shown root and not under one of them does not call `createProject`.
- [ ] A path under a shown root still posts `name`, `path`, and `init_git`.
- [ ] The server 403 text is still shown when a submit is attempted and the server rejects it.

## Test strategy

New test under `web/src`. Do not edit existing test files. Run the web test runner for the projects form. No live daemon.
