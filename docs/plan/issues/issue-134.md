---
id: issue-134
title: Remove unused VCS MCP tools and guard against vcs tool regression
parent: null
branch: issue/issue-134
deps: []
source_tasks: [task-001]
domain: api
---

# issue-134: Remove unused VCS MCP tools and guard against vcs tool regression

## Intent

CI (`go test -race ./...`) fails on `master` in `internal/mcp/vcs_forge_tools_test.go` (`TestVCSTools_RealGitWorktree`) because `vcs.commit` runs `git commit` with no global git author identity on clean runners. `RegisterVCSTools` and all `vcs.*` MCP tools are dead code in production—never wired into `cmd/roam` or `internal/server`—because external CLI agents handle Git writes via their own shell/MCP tools. Delete the unused `vcs.*` MCP tool files and update `internal/mcp/no_forge_test.go` so `internal/mcp` stays free of both `forge.*` and `vcs.*` tools.

## Inputs

- `internal/mcp/vcs_tools.go` (`RegisterVCSTools`, `wrapVCSError`)
- `internal/mcp/vcs_forge_tools.go` (`VCSToolsConfig`, `ReadBlobOutput`, `CommitOutput`, `PushOutput`, `RevertOutput`, `decodeToolArgs`)
- `internal/mcp/vcs_forge_tools_test.go` (`TestRegisterVCSTools_RegistersAllSevenWithValidSchemas`, `TestVCSTools_RealGitWorktree`)
- `internal/mcp/no_forge_test.go` (`TestNoForgePackageOrToolsFiles`, `TestVCSToolsRegisterAndRunWithoutForge`)
- `internal/mcp/skill_tools.go`, `internal/mcp/ui_tools.go`, `internal/mcp/skill_ui_tools.go`, `internal/mcp/registry.go`, `internal/mcp/server.go` (check whether `decodeToolArgs` is shared with `skill_tools.go`/`ui_tools.go` before deleting)

## Outputs

- `internal/mcp/vcs_tools.go` deleted
- `internal/mcp/vcs_forge_tools.go` deleted (moving `decodeToolArgs` into `internal/mcp/registry.go` or `internal/mcp/skill_ui_tools.go` if still called by `skill_tools.go`/`ui_tools.go`)
- `internal/mcp/vcs_forge_tools_test.go` deleted
- `internal/mcp/no_forge_test.go` updated to assert `internal/mcp/vcs_tools.go` and `internal/mcp/vcs_forge_tools.go` are absent and no file in `internal/mcp` imports `github.com/AliSaleemHasan/roam/internal/vcs`

## Sub-tasks

1. Check callers of `decodeToolArgs` in `internal/mcp/` and relocate it to `internal/mcp/registry.go` (or `skill_ui_tools.go`) if used by `skill_tools.go` or `ui_tools.go`; verify zero callers of `RegisterVCSTools` exist outside `internal/mcp`.
2. Delete `internal/mcp/vcs_tools.go`, `internal/mcp/vcs_forge_tools.go`, and `internal/mcp/vcs_forge_tools_test.go`.
3. Update `internal/mcp/no_forge_test.go` to remove `TestVCSToolsRegisterAndRunWithoutForge` and add regression guards asserting `vcs_tools.go`, `vcs_forge_tools.go`, `forge_tools.go`, and `internal/forge` do not exist and `internal/mcp` does not import `internal/vcs`.

## Acceptance criteria

- [ ] `internal/mcp/vcs_tools.go`, `internal/mcp/vcs_forge_tools.go`, and `internal/mcp/vcs_forge_tools_test.go` are removed, and no file under `internal/mcp/` imports `internal/vcs`. Evidence: `go test -race -count=1 ./internal/mcp` exits 0 with `no_forge_test.go` passing.
- [ ] Clean-CI environment test run for `internal/mcp` passes with no global git config. Evidence: `env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" go test -race -count=1 ./internal/mcp` exits 0.
- [ ] Connected feature — MCP registry, server, skill tools, and UI tools remain intact. Evidence: `TestRegisterSkillTools_*`, `TestRegisterUITools_*`, `internal/mcp/registry_test.go`, and `internal/mcp/server_test.go` pass under `go test -race -count=1 ./internal/mcp`.
- [ ] Connected feature — OpenAI tool-calling loop remains intact and compiles cleanly. Evidence: `go vet ./...` and `go test -race -count=1 ./internal/agent` exit 0.

## Test strategy

Run `go vet ./...`, `go test -race -count=1 ./internal/mcp ./internal/agent`, and the clean-CI `env -i` command from Acceptance criterion 2 with empty `HOME` and `GIT_CONFIG_GLOBAL=/dev/null`. Verify `grep -rn "RegisterVCSTools\|internal/vcs" internal/mcp/` returns no production matches. Proof is command exit status 0 and stdout/stderr output outside git.
