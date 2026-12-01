---
id: issue-080
title: Make VCS (.git) optional in SessionEngine workspace acquisition and checkpoints
parent: null
branch: issue/issue-080
deps: []
source_tasks: [task-003]
domain: api
---

# issue-080: Make VCS (.git) optional in SessionEngine workspace acquisition and checkpoints

## Intent

Projects without `.git` (such as a plain notes folder) AND freshly `git init`-ed folders with zero commits (`code/notes` with `init_git: true`) currently fail to start or stop sessions because `SessionEngine.acquireWorkspace` unconditionally invokes `git worktree add ... HEAD` and `saveFailureCheckpoint` unconditionally invokes `vcs.CaptureSnapshot` (`git rev-parse`). Making VCS strictly optional lets sessions run, pause, and stop cleanly in plain folders and commitless git repos while preserving worktrees and git snapshots for committed git repos.

## Inputs

- `internal/session/engine.go` (`Create`, `acquireWorkspace`, `releaseSessionResources`)
- `internal/session/checkpoint.go` (`saveFailureCheckpoint`)
- `internal/vcs/` (`CaptureSnapshot`, `WorktreeManager`)

## Outputs

- `SessionEngine.acquireWorkspace` checks whether `projectPath` is a git repository with a resolvable `HEAD` commit (`git rev-parse --verify HEAD`) before creating a worktree.
  - When `useWorktree` is requested AND `projectPath` has a valid `HEAD`, it creates a git worktree as before.
  - When `projectPath` is not a git repo OR has no `HEAD` commit yet, it falls back cleanly to running in-place in `projectPath` with the writer lease (`effectiveUseWorktree = false`), returning the actual `effectiveUseWorktree` so `managedSession.useWorktree` and cleanup release the writer lease rather than calling `Worktrees.Remove`.
- `saveFailureCheckpoint` in `internal/session/checkpoint.go` handles non-git directories and commitless git repos gracefully: when `workDir` has no `.git` / `HEAD`, it skips `vcs.CaptureSnapshot` and persists a valid checkpoint with empty git diff/status instead of failing `Stop` or recoverable error handling.
- Tests in `internal/session/non_git_session_test.go`.

## Sub-tasks

1. Update `SessionEngine.acquireWorkspace` and `Create` in `internal/session/engine.go` to detect whether `projectPath` has a valid git `HEAD` and fall back to in-place writer-lease execution when VCS is absent or has no commits.
2. Update `saveFailureCheckpoint` in `internal/session/checkpoint.go` to tolerate non-git and commitless-git directories without failing `Stop` or error checkpointing.
3. Verify with `go test -race -count=1 -v ./internal/session/... ./internal/server/... ./cmd/roam/...`.

## Acceptance criteria

- [ ] Starting, sending input to, and stopping a session on a plain non-git folder (no `.git` anywhere in its ancestry) succeeds with `useWorktree: true` (default), zero `"not a git repository"` errors, and clean resource release.
- [ ] Starting, sending input to, and stopping a session on a freshly `git init -b main` folder with zero commits succeeds with `useWorktree: true` (default) and zero `"invalid reference: HEAD"` or `"not a git repository"` errors.
- [ ] Committed git repositories continue to use git worktrees and capture full git snapshots on checkpoint unchanged.
- [ ] `go test -race -count=1 ./internal/session/... ./internal/server/...` passes.

## Test strategy

Create `internal/session/non_git_session_test.go` using real temporary directories (both a plain non-git directory outside any git repo and a freshly `git init -b main` directory with 0 commits), a real `WorktreeManager`, and a real SQLite store. Run `go test -race -count=1 -v ./internal/session/... ./internal/server/...`.
