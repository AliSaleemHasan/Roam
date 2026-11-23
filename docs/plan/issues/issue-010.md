---
id: issue-010
title: Capture tracked and untracked files for checkpoint diff snapshots
parent: issue-008
branch: issue/issue-008
deps: [issue-009]
source_tasks: [task-004]
domain: data
---

# issue-010: Capture tracked and untracked files for checkpoint diff snapshots

## Intent
Provide deterministic checkpoint snapshot capture that includes both tracked `git diff` patches and newly created untracked files so crash recovery and cross-model handoffs never miss new files.

## Inputs
- `issue-009` (`internal/vcs/worktree.go`)

## Outputs
- `internal/vcs/snapshot.go`

## Sub-tasks
1. Implement `CaptureSnapshot(ctx, workdir, maxBytes)` recording `HEAD` SHA, tracked `git diff HEAD`, and untracked non-ignored files (`git ls-files --others --exclude-standard`).
2. Read untracked text file excerpts (skipping binaries) into a structured `UntrackedManifest` JSON slice while respecting `maxBytes`.
3. Add deterministic truncation metadata when tracked diff + untracked content exceeds the 2 MB cap.

## Acceptance criteria
- [ ] `CaptureSnapshot` captures modified tracked files AND newly created untracked files without modifying the repo's real git index.
- [ ] Gitignored files (e.g., `node_modules`, `.env` if ignored) are excluded.
- [ ] Snapshots exceeding `maxBytes` truncate cleanly with `Truncated: true` and preserve the changed file list.

## Test strategy
Unit tests in `internal/vcs/snapshot_test.go` verifying tracked edits, new untracked files, binary skipping, `.gitignore` exclusion, and size cap truncation.
