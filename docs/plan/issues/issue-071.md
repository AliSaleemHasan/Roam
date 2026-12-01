---
id: issue-071
title: Remove internal/forge, MCP forge tools, and drone/go-scm dependency
parent: null
branch: issue/issue-071
deps: []
source_tasks: [task-001]
domain: infra
---

# issue-071: Remove internal/forge, MCP forge tools, and drone/go-scm dependency

## Intent

`internal/forge` and `internal/mcp/forge_tools.go` are never wired into `cmd/roam`, and external GitHub/GitLab/Gitea access belongs to user MCP servers rather than custom Roam drivers. Removing `internal/forge/`, the forge MCP tool bindings, and `github.com/drone/go-scm` eliminates dead code and shrinks the dependency tree.

## Inputs

- `internal/forge/` (entire package)
- `internal/mcp/forge_tools.go` and `internal/mcp/vcs_forge_tools_test.go`
- `go.mod` and `go.sum`

## Outputs

- `internal/forge/` directory deleted completely.
- `internal/mcp/forge_tools.go` deleted and `internal/mcp/vcs_forge_tools_test.go` trimmed (or renamed to `vcs_tools_test.go`) to retain only local VCS MCP tool tests.
- `github.com/drone/go-scm` removed from `go.mod` and `go.sum` via `go mod tidy`.

## Sub-tasks

1. Delete `internal/forge/` and `internal/mcp/forge_tools.go`.
2. Remove the forge mock and `RegisterForgeTools` test cases from `internal/mcp/vcs_forge_tools_test.go` while preserving all local VCS tool tests.
3. Run `go mod tidy` to remove `github.com/drone/go-scm` and verify `go test -race ./internal/mcp/...`.

## Acceptance criteria

- [ ] `internal/forge/` does not exist and no file in the repository imports `internal/forge` or `github.com/drone/go-scm`.
- [ ] `go.mod` does not contain `github.com/drone/go-scm`.
- [ ] `go test -race ./internal/mcp/...` passes with local VCS MCP tools intact.

## Test strategy

Run `go mod tidy`, `go vet ./...`, and `go test -race ./internal/mcp/... ./internal/agent/...`.
