---
id: issue-009
title: Implement Git worktree pool, GC, and single-writer working-tree lease
parent: issue-008
branch: issue/issue-008
deps: [issue-008]
source_tasks: [task-004]
domain: data
---

# issue-009: Implement Git worktree pool, GC, and single-writer working-tree lease

## Intent
Isolate parallel agent sessions inside per-session `git worktree` directories so open desktop editor files stay untouched, and enforce a per-path single-writer lease when a session opts out of worktrees.

## Inputs
- `issue-008` (`internal/vcs/git.go`)

## Outputs
- `internal/vcs/worktree.go`, `internal/vcs/lease.go`

## Sub-tasks
1. Implement `WorktreeManager` (`Create(repoPath, sessionID, baseRef)`, `Remove`, `PruneStale`) storing worktrees under `~/.roam/worktrees/<session-id>`.
2. Implement an in-memory `WriterLease` registry keyed by canonical working-tree path returning `ErrWorkingTreeBusy` when a second writer tries to acquire an active non-worktree path.
3. Ensure worktree creation works cleanly on repos with uncommitted edits in the main working tree.

## Acceptance criteria
- [ ] Two parallel sessions on the same repo get isolated worktree paths without disturbing dirty files in the main checkout.
- [ ] Acquiring two concurrent non-worktree leases on the same canonical path fails the second with `ErrWorkingTreeBusy`.
- [ ] `Remove` and `PruneStale` clean up worktree directories and `git worktree list` entries.

## Test strategy
Unit tests in `internal/vcs/worktree_test.go` with real `git` repos in `t.TempDir()` testing dirty main trees, concurrent leases, and cleanup.
