---
id: issue-079
title: Handle missing project folders explicitly (DIRECTORY_NOT_FOUND vs create_dir) in POST /api/v1/projects
parent: null
branch: issue/issue-079
deps: []
source_tasks: [task-002]
domain: api
---

# issue-079: Handle missing project folders explicitly (DIRECTORY_NOT_FOUND vs create_dir) in POST /api/v1/projects

## Intent

`POST /api/v1/projects` currently accepts any path inside an allowed workspace root without checking whether the directory exists on disk. When a user enters a non-existent folder with `init_git: false`, Roam silently creates a broken project; with `init_git: true`, `git init` crashes with a 500 error. Checking directory existence and supporting an explicit `create_dir: true` opt-in gives users a clear, safe choice: either do not create the project and report that the folder does not exist, or create the folder on demand.

## Inputs

- `internal/server/handlers_projects.go` (`createProjectRequest`, `createProject`, `classifyAPIError`)
- `internal/config/paths.go` (`ValidateWorkspacePath`)

## Outputs

- `createProjectRequest` accepts optional `CreateDir bool` (`json:"create_dir,omitempty"`).
- In `createProject`, after `config.ValidateWorkspacePath(h.deps.WorkspaceRoots, req.Path)`:
  - If `os.Stat(canonical)` returns `os.ErrNotExist`:
    - When `req.CreateDir` is `false`: return `404 Not Found` RFC 9457 `problem+json` with code `DIRECTORY_NOT_FOUND` and plain-English detail naming the missing folder, and do **not** create the project in SQLite.
    - When `req.CreateDir` is `true`: call `os.MkdirAll(canonical, 0o755)` (only after `ValidateWorkspacePath` succeeded) and proceed with project creation (and optional `init_git`).
  - If `os.Stat(canonical)` exists and is not a directory (e.g. a regular file): return `400 Bad Request` (`BAD_REQUEST`) explaining the path is not a directory.
  - If `req.InitGit` is `false` and `filepath.Join(canonical, ".git")` exists, record `vcsType = "git"`; otherwise leave `vcsType = ""`.
- Tests in `internal/server/project_directory_test.go`.

## Sub-tasks

1. Add `CreateDir` handling, `os.Stat` existence/directory check, `404 DIRECTORY_NOT_FOUND` RFC 9457 response, safe `os.MkdirAll`, and existing-`.git` detection to `createProject` in `internal/server/handlers_projects.go`.
2. Verify with `go test -race -count=1 -v ./internal/server/...`.

## Acceptance criteria

- [ ] `POST /api/v1/projects` for a non-existent folder with `create_dir: false` (or omitted) returns `404` with `code: "DIRECTORY_NOT_FOUND"`, does not create the folder on disk, and does not insert a project row in SQLite.
- [ ] `POST /api/v1/projects` for a non-existent folder inside an allowed root with `create_dir: true` creates the directory on disk and returns `201 Created` (both with `init_git: false` and `init_git: true`).
- [ ] `POST /api/v1/projects` for a non-existent folder outside allowed workspace roots with `create_dir: true` returns `403 FORBIDDEN` and does NOT create the directory on disk.
- [ ] `POST /api/v1/projects` for a path pointing to a regular file returns `400 BAD_REQUEST`.
- [ ] `go test -race -count=1 ./internal/server/...` passes.

## Test strategy

Create `internal/server/project_directory_test.go` using real temporary workspace roots, real filesystem directories/files, and a real SQLite store to exercise all 4 outcomes. Run `go test -race -count=1 -v ./internal/server/...`.
