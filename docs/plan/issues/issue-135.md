---
id: issue-135
title: Trim internal/vcs to read-only local Git, snapshots, and worktrees
parent: null
branch: issue/issue-135
deps: [issue-134]
source_tasks: [task-002]
domain: data
---

# issue-135: Trim internal/vcs to read-only local Git, snapshots, and worktrees

## Intent

Once `internal/mcp/vcs_tools.go` is removed in `issue-134`, `GitDriver.Commit`, `Push`, `Revert`, `ReadBlob`, and `Status` (along with `StatusResult`, `FileStatus`, `BlobResult`, `remoteTimeout`, `validatePaths`, and porcelain-status parsing) have zero callers in production. Narrow `internal/vcs` to the local read-only Git operations Roam actually uses (`HeadSHA`, `DiffStat`, `DiffFile`), plus `CaptureSnapshot`, `WorktreeManager`, and `WriterLease`, so Roam cannot mutate Git history or talk to remote Git hosts.

## Inputs

- `internal/vcs/vcs.go` (`VCS` interface and types)
- `internal/vcs/git.go` (`GitDriver`, methods, timeouts, validators)
- `internal/vcs/git_parse.go` (`parsePorcelainStatus`, `parseStatusBranch`, `mapPorcelainStatus`, `parseNumstat`)
- `internal/vcs/git_test.go`
- `internal/server/handlers_test.go` (`fakeGit` stub implementing `vcs.VCS`)
- Connected callers: `internal/server/handlers_projects.go`, `internal/server/cache.go`, `internal/vcs/snapshot.go`, `internal/vcs/worktree.go`, `internal/session/`

## Outputs

- `internal/vcs/vcs.go`: `VCS` narrowed to `DiffStat`, `DiffFile`, `HeadSHA`; unused `FileStatus`, `StatusResult`, `BlobResult` removed
- `internal/vcs/git.go` and `internal/vcs/git_parse.go`: `Status`, `ReadBlob`, `Commit`, `Revert`, `Push`, `defaultRemoteTimeout`, `remoteTimeout`, `validatePaths`, and porcelain status parsers removed (keeping `validateRef` used by `worktree.go` and `parseNumstat` used by `DiffStat`)
- `internal/vcs/git_test.go` updated to test `HeadSHA`, `DiffStat`, `DiffFile` (including truncation, dash-prefixed path flag-injection safety, and context cancellation/timeout) without removed write methods
- `internal/server/handlers_test.go`: dead stub methods removed from `fakeGit`

## Sub-tasks

1. Narrow `vcs.VCS` in `internal/vcs/vcs.go` and delete unused methods, types, remote timeout fields, and porcelain-status helpers from `internal/vcs/git.go` and `internal/vcs/git_parse.go`.
2. Update `internal/vcs/git_test.go` to keep read-only coverage (`HeadSHA`, `DiffStat`, `DiffFile`, truncation, dash-prefixed path safety, context cancellation/deadline) and drop tests for removed methods.
3. Trim `fakeGit` in `internal/server/handlers_test.go` to match the narrowed `vcs.VCS` interface and verify all `internal/vcs`, `internal/server`, `internal/session`, and `cmd/roam` builds/tests pass.

## Acceptance criteria

- [ ] `vcs.VCS` and `GitDriver` expose only `HeadSHA`, `DiffStat`, and `DiffFile` (no `Commit`, `Push`, `Revert`, `ReadBlob`, or `Status` methods, and no `git commit`/`git push`/`git checkout` calls in `internal/vcs/`). Evidence: `go vet ./...` and `go test -race -count=1 ./internal/vcs` exit 0.
- [ ] Read-only Git safety invariants remain locked: `DiffFile` truncation, dash-prefixed path `--` separator protection, and context cancellation/timeout. Evidence: `go test -race -count=1 -v ./internal/vcs` shows all remaining `TestGitDriver*`, `TestCaptureSnapshot*`, `TestWorktreeManager*`, and `TestWriterLease*` passing.
- [ ] Connected feature — Project Diff Drawer API and diff cache still work unchanged. Evidence: `go test -race -count=1 ./internal/server` exits 0, including `project_diff_problem_test.go` and `handlers_test.go` cache tests.
- [ ] Connected feature — Session worktrees, writer leases, non-git sessions, and checkpoints still work unchanged. Evidence: `go test -race -count=1 ./internal/session` and `go build ./cmd/roam` exit 0.

## Test strategy

Run `go vet ./...`, `go test -race -count=1 ./internal/vcs ./internal/server ./internal/session`, and `go build ./cmd/roam`. Also run the clean-CI `env -i` check (`HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1`) across `./internal/vcs ./internal/server ./internal/session`. Proof is command exit status 0 and test output outside git.
