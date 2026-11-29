---
id: issue-054
title: Add roam init and the empty-root hint
parent: null
branch: issue/issue-054
deps: []
source_tasks: [task-001]
domain: api
---

# issue-054: Add roam init and the empty-root hint

## Intent

A new install has no workspace roots, so creating a project fails with "no workspace roots configured". `roam init` writes `~/.roam/config.yaml`. `roam up` tells the user to run that command when the list is empty, and still starts.

## Inputs

- `cmd/roam/cli.go`
- `internal/config/loader.go`
- `docs/plan/plan.md`

## Outputs

- Subcommand `roam init` on the help list.
- A config file whose only root is an existing directory.
- A startup hint when `workspace_roots` is empty.

## Sub-tasks

1. Add a test that `roam init` writes the current directory, that `--root` overrides it, that a second run leaves the file unchanged, and that a missing directory writes nothing.
2. Add the command and the `roam up` hint.

## Acceptance criteria

- [ ] `roam init` with no args writes `workspace_roots` containing the absolute current directory and prints that project paths must be inside that root.
- [ ] `roam init --root <existing-dir>` writes that directory instead.
- [ ] An existing `config.yaml` is not modified. A missing directory does not create a file and exits non-zero.
- [ ] `roam up` with no roots prints `roam init` and does not fail startup because of that hint.

## Test strategy

New tests under `cmd/roam`. Do not edit existing tests unless one asserts the full startup text and rejects the new hint. The user ordered that hint. Run `go test ./cmd/roam/`. No live tailnet.
