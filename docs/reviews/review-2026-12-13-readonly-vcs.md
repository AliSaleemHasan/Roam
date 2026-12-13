# Code elevation — issue-135 read-only internal/vcs

- Date: 2026-12-13
- Mode: auto-apply
- Scope: `internal/vcs/vcs.go`, `internal/vcs/git.go`, `internal/vcs/git_parse.go`

## Summary
Reviewed `internal/vcs/vcs.go`, `internal/vcs/git.go`, and `internal/vcs/git_parse.go` (plus immediate interfaces and callers in `internal/vcs/snapshot.go`, `internal/vcs/worktree.go`, `internal/vcs/lease.go`, `internal/server/handlers_projects.go`, and `internal/server/cache.go`) against all 13 dimensions of `analysis-checklist.md`.

Narrowing `vcs.VCS` and `GitDriver` to `HeadSHA`, `DiffStat`, and `DiffFile` removes all mutating and remote Git operations (`Commit`, `Push`, `Revert`, `ReadBlob`, `Status`), unused result structs (`FileStatus`, `StatusResult`, `BlobResult`), `remoteTimeout`, `validatePaths`, and porcelain-status parsers. Interface segregation, dependency inversion (`internal/server` depends only on `vcs.VCS`), Liskov substitution, bounded stdout/stderr/timeout enforcement, `GIT_TERMINAL_PROMPT=0`, direct `exec.CommandContext` invocation without shell interpolation, `--` flag-injection protection in `DiffFile`, and pure numstat parsing all hold cleanly. Zero `[MUST-FIX]` findings were found; no production or test files were modified.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [NICE-TO-HAVE] 1. Single Responsibility (SRP) — `validateRef` lives in `git.go` with only a `worktree.go` caller
- File: `internal/vcs/git.go:163-168`
- Smell: After removing `ReadBlob` and `Push`, `git.go` no longer calls `validateRef`; its sole caller is `WorktreeManager.Create` in `internal/vcs/worktree.go:31`.
- Change: Not applied (`NICE-TO-HAVE` only; `auto-apply` is scoped to `MUST-FIX` and moving it would touch `worktree.go` outside the issue diff).
- Status: deferred

### [NICE-TO-HAVE] 6. DRY and KISS — `runBounded` still takes a redundant `timeout` parameter
- File: `internal/vcs/git.go:83`
- Smell: With `remoteTimeout` removed, every caller of `runBounded` across `git.go`, `snapshot.go`, and `worktree.go` passes `d.localTimeout`, making the `timeout time.Duration` parameter redundant.
- Change: Not applied (`NICE-TO-HAVE` only; simplifying the signature would also touch `snapshot.go` and `worktree.go`).
- Status: deferred

### [NICE-TO-HAVE] 8. Cyclomatic complexity — `DiffStat` ignores the `truncated` flag from `runBounded`
- File: `internal/vcs/git.go:50`
- Smell: `DiffStat` discards the `truncated` return value from `runBounded(..., maxMetadataBytes, "diff", "--numstat", "-z")`. If numstat output ever exceeded 8 MiB, `parseNumstat` would silently drop or truncate the final entry rather than returning an explicit truncation error.
- Change: Not applied (`NICE-TO-HAVE` only; 8 MiB of numstat metadata is well beyond normal repo scale and `DiffStat` has no `Truncated` contract).
- Status: deferred

### [NICE-TO-HAVE] 9. Error encapsulation — `parseNumstat` errors skip `ErrCommandFailed` and NUL-byte rejections say "must not be empty"
- File: `internal/vcs/git_parse.go:36-40`, `internal/vcs/git.go:149-161`
- Smell: `parseNumstat` formats integer-parse failures with bare `fmt.Errorf` instead of wrapping `ErrCommandFailed`, and `validateRepoDir`/`validatePath` emit `"must not be empty"` even when rejecting non-empty strings containing `\x00` (though they still wrap `ErrInvalidArgument`).
- Change: Not applied (`NICE-TO-HAVE` only; callers handle all `DiffStat` errors uniformly and branch only on `ErrInvalidArgument` where needed).
- Status: deferred

## Tests
- `go vet ./...` — passed (exit 0)
- `go test -race -count=1 ./internal/vcs ./internal/server ./internal/session` — passed (`internal/vcs` 1.257s, `internal/server` 12.763s, `internal/session` 3.601s)
- `go build ./cmd/roam` — passed (exit 0)

No production files or test files were edited.

## Follow-ups
None. No public API renames.
