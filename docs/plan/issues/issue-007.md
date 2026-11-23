---
id: issue-007
title: Implement OS keychain/env secret vault and symlink workspace path guard
parent: issue-006
branch: issue/issue-006
deps: [issue-006]
source_tasks: [task-003]
domain: infra
---

# issue-007: Implement OS keychain/env secret vault and symlink workspace path guard

## Intent
Keep API credentials out of YAML/SQLite via an OS keychain + env var resolver, and enforce symlink-resolved path containment inside configured `workspace_roots`.

## Inputs
- `issue-006` (`internal/config/types.go`)

## Outputs
- `internal/config/secrets.go`, `internal/config/paths.go`

## Sub-tasks
1. Implement `SecretVault` resolving provider keys from OS keychain (behind a testable interface) with environment variable fallback, and returning active secret strings for logger redaction.
2. Implement `ValidateWorkspacePath(roots []string, target string)` using `filepath.Clean` + `filepath.EvalSymlinks` (resolving parent directories for not-yet-created projects) to block `..` and symlink escapes.
3. Reject inline plaintext secret fields in YAML validation if accidentally configured.

## Acceptance criteria
- [ ] `SecretVault` resolves from env var or mock keychain without writing secrets to disk.
- [ ] `ValidateWorkspacePath` accepts valid nested paths and rejects `../` traversal and symlinks pointing outside `workspace_roots`.
- [ ] New project paths under an allowed root validate cleanly before directory creation.

## Test strategy
Unit tests in `internal/config/` creating real temporary directories and symlinks in `t.TempDir()` to prove traversal and symlink-escape rejection.
