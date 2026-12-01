# Roam — Grok Model Discovery, Missing Project Folder Handling & Optional VCS Plan

## Problem Statement

Live testing against `./bin/roam up --lan` surfaced three concrete gaps:

1. **Grok models are not listed**: `grok` (`protocol: pty`) is skipped by `Scanner.Scan` (which only probes `ProtocolACP` agents) and by `MergeBundle` (which only refreshes `ProtocolACP` model lists). The real `grok` CLI (`grok 1.0.92`) exposes `grok models` (`grok-4.7`, `grok-4.7-build-fast`, `grok-4.6`, `grok-4.5`) and accepts `--model <MODEL>`.
2. **Missing project folders are not handled explicitly**: `POST /api/v1/projects` calls `config.ValidateWorkspacePath`, which allows non-existent paths inside an allowed workspace root, and never checks `os.Stat(canonical)`. With `init_git: false`, Roam silently inserts a broken project pointing to a non-existent directory; with `init_git: true`, `git init` fails with a raw 500 `no such file or directory`. Users need a clear choice: either reject missing folders without creating the project, or explicitly opt in (`create_dir: true`) to create the folder.
3. **Projects require `.git` / a `HEAD` commit to start or stop sessions**: `SessionEngine.Create` defaults to `useWorktree = true` and unconditionally runs `git worktree add ... HEAD`, and `saveFailureCheckpoint` unconditionally calls `vcs.CaptureSnapshot` (`git rev-parse`). Plain folders with no `.git` AND freshly `git init`-ed folders with zero commits (e.g. `code/notes`) both fail with `"not a git repository (or any of the parent directories): .git"` or `"invalid reference: HEAD"`. VCS must be strictly optional.

## Tasks & Parallel Tracks

- **task-001 (`issue-078`, parallel root)**: Probe `grok models` during discovery, refresh PTY models in `MergeBundle`, and pass `--model <ModelID>` in `PTYAdapter.StartSession`. Verified against the real `/home/ash/.grok/bin/grok` binary on `PATH`.
- **task-002 (`issue-079`, parallel root)**: Validate folder existence in `POST /api/v1/projects`: return `404 DIRECTORY_NOT_FOUND` (without creating the project) when missing and `create_dir` is false; create the directory safely via `os.MkdirAll` inside allowed roots when `create_dir: true`; auto-detect `.git` for `vcs_type`.
- **task-003 (`issue-080`, parallel root)**: Make VCS optional in `SessionEngine.acquireWorkspace` and `saveFailureCheckpoint`: fall back cleanly to in-place writer-lease execution when a project folder is not a git repo or has no `HEAD` commit, and save a non-VCS checkpoint on stop/failure without error.
- **task-004 (`issue-081`, depends on `078`, `079`, `080`)**: Update `web/src/api/client.ts` and `web/src/pages/ProjectsPanel.tsx` for the missing-folder prompt ("Folder doesn't exist — create it & add project" vs cancel), rebuild embedded PWA (`make build-pwa`), and extend real-daemon browser UI E2E (`ui-e2e.mjs`) to verify real `grok` models in the Model `<select>`, real missing-folder rejection & creation clicks, and a plain non-git project working end-to-end.
