---
id: issue-050
title: Expose workspace_roots in /api/v1/capabilities
parent: null
branch: issue/issue-050
deps: []
source_tasks: [task-025]
domain: api
---

# issue-050: Expose workspace_roots in /api/v1/capabilities

## Intent

`POST /api/v1/projects` requires a `path` inside `WorkspaceRoots`, but `GET /api/v1/capabilities` does not currently return `workspace_roots`. Return `workspace_roots` (as a non-nil JSON string array) in `GET /api/v1/capabilities` so the phone UI can display configured workspace roots when adding a project.

## Inputs

- `docs/plan/phone-sessions-plan.md`
- `internal/server/handlers_projects.go`

## Deliverables

- Include `WorkspaceRoots []string` (`json:"workspace_roots"`) in the `getCapabilities` response in `internal/server/handlers_projects.go` (defaulting to `[]string{}` when empty so JSON encodes `[]` rather than `null`).
- Add a new test file `internal/server/capabilities_roots_test.go` verifying `GET /api/v1/capabilities` returns `workspace_roots` alongside `agents`, `providers`, `skills`, and `forges`.

## Acceptance Criteria

- [ ] `GET /api/v1/capabilities` returns `"workspace_roots": [...]` matching `APIDeps.WorkspaceRoots` (and `[]` when empty).
- [ ] All existing capability fields (`agents`, `providers`, `skills`, `forges`) remain unchanged.
- [ ] `go test -race ./internal/server` passes.
