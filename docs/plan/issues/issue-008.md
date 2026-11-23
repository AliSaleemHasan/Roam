---
id: issue-008
title: Define VCS interface and Git CLI status, diff stat, and hunk reader
parent: null
branch: issue/issue-008
deps: [issue-002]
source_tasks: [task-004]
domain: data
---

# issue-008: Define VCS interface and Git CLI status, diff stat, and hunk reader

## Intent
Create the pluggable `VCS` interface (`git` first, leaving room for `jj`/`hg`) and implement core read/write `git` CLI commands with strict 15s/60s timeouts and lazy diff/file blob reading.

## Inputs
- `docs/plan/plan.md` §4, §7
- `issue-002` (`internal/logging`)

## Outputs
- `internal/vcs/vcs.go`, `internal/vcs/git.go`

## Sub-tasks
1. Define the `VCS` interface (`Status`, `DiffStat`, `DiffFile`, `ReadBlob`, `Commit`, `Push`, `Revert`, `HeadSHA`).
2. Implement `GitDriver` shelling out to `git` with `exec.CommandContext` timeouts (15s local, 60s push/fetch) and sanitized path arguments (`--`).
3. Implement lazy `DiffStat` (`git diff --numstat`) and per-file `DiffFile` / `ReadBlob` with truncation flags for large files.

## Acceptance criteria
- [ ] `Status`, `DiffStat`, `DiffFile`, `Commit`, `Revert`, and `HeadSHA` work against a real temporary Git repository.
- [ ] Path arguments starting with `-` cannot inject git flags (`--` separator enforced).
- [ ] Commands respect `context.Context` cancellation and timeout bounds.

## Test strategy
Integration unit tests in `internal/vcs/git_test.go` running real `git` commands inside `t.TempDir()`.
