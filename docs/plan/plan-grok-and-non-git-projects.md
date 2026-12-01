# Roam — Uniform Agent Model Discovery, Missing Project Folder Handling & Optional VCS Plan

## Problem Statement

Live testing against `./bin/roam up --lan` surfaced three concrete gaps:

1. **Model discovery is not uniform across agents**: `Scanner.Scan` only probes `ProtocolACP` agents and `MergeBundle` only refreshes `ProtocolACP` models, leaving non-ACP CLI agents (such as `grok`) with empty model lists. Roam is a thin bridge and must list models **the same way for every agent** with **zero per-agent custom code** or agent-specific parsers:
   - Use the generic ACP handshake (`initialize` + `session/new` `models.availableModels`) when an agent speaks ACP.
   - Use **one generic `<command> models` CLI probe + one generic line parser** uniformly for any CLI agent (PTY agents, or ACP agents whose handshake returns empty), handling tab-delimited `<id>\t<label>`, bulleted `* <id> (default)` / `- <id>`, and plain `<id>` lines with zero agent-name conditionals.
   - Refresh `Models` uniformly in `MergeBundle` for every agent regardless of protocol.
2. **Missing project folders are not handled explicitly**: `POST /api/v1/projects` calls `config.ValidateWorkspacePath` (which allows non-existent paths inside an allowed workspace root) and never checks `os.Stat(canonical)`. With `init_git: false`, Roam silently inserts a broken project; with `init_git: true`, `git init` fails with a raw 500 error. Users need a clear choice: reject missing folders (`404 DIRECTORY_NOT_FOUND`, project not created) OR explicitly opt in (`create_dir: true`) to create the folder.
3. **Projects require `.git` / a `HEAD` commit to start or stop sessions**: `SessionEngine.Create` defaults to `useWorktree = true` and unconditionally runs `git worktree add ... HEAD`, and `saveFailureCheckpoint` unconditionally calls `vcs.CaptureSnapshot` (`git rev-parse`). Plain folders with no `.git` AND freshly `git init`-ed folders with zero commits (e.g. `code/notes`) both fail. VCS must be strictly optional.

## Tasks & Parallel Tracks

- **task-001 (`issue-078`, parallel root)**: Unify agent model discovery in `internal/discovery/` (generic ACP probe + universal `<command> models` CLI probe with one generic parser, zero per-agent code, protocol-agnostic `MergeBundle` refresh) and forward `--model <ModelID>` uniformly in `PTYAdapter.StartSession`. Verified against real installed binaries (`agy` and `grok`) on `PATH`.
- **task-002 (`issue-079`, parallel root)**: Validate folder existence in `POST /api/v1/projects`: return `404 DIRECTORY_NOT_FOUND` (without creating the project) when missing and `create_dir` is false; create the directory safely via `os.MkdirAll` inside allowed roots when `create_dir: true`; auto-detect `.git` for `vcs_type`.
- **task-003 (`issue-080`, parallel root)**: Make VCS optional in `SessionEngine.acquireWorkspace` and `saveFailureCheckpoint`: fall back cleanly to in-place writer-lease execution when a project folder is not a git repo or has no `HEAD` commit, and save a non-VCS checkpoint on stop/failure without error.
- **task-004 (`issue-081`, depends on `078`, `079`, `080`)**: Update `web/src/api/client.ts` and `web/src/pages/ProjectsPanel.tsx` for the missing-folder prompt ("Create folder & add project" vs "Cancel"), rebuild embedded PWA (`make build-pwa`), and extend real-daemon browser UI E2E (`ui-e2e.mjs`) to verify real `agy` & `grok` models in the Model `<select>`, real missing-folder rejection & creation clicks, and a plain non-git project working end-to-end.
