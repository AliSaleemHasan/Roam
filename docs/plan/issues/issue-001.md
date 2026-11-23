---
id: issue-001
title: Init Go module, monorepo layout, .gitignore, and CLI skeleton
parent: null
branch: issue/issue-001
deps: []
source_tasks: [task-001]
domain: infra
---

# issue-001: Init Go module, monorepo layout, .gitignore, and CLI skeleton

## Intent
Establish the Go module, directory skeleton (`cmd/roam/`, `internal/`, `web/`, `site/`), ignore rules (including `.obsidian/`), and minimal CLI entrypoint so every downstream subsystem builds in one predictable layout.

## Inputs
- `docs/plan/plan.md` §3, §4, §9

## Outputs
- `go.mod`, `.gitignore`, `cmd/roam/main.go`, `internal/` package stubs

## Sub-tasks
1. Initialize `go.mod` targeting Go 1.24+ with `CGO_ENABLED=0` compatibility and create `.gitignore` excluding `.obsidian/`, `merge-test/`, build artifacts, and `*.db*`.
2. Create `cmd/roam/main.go` parsing top-level subcommands (`up`, `devices`, `provider`, `agent`, `status`, `version`) with clean exit codes and usage help.
3. Add minimal package stubs under `internal/` matching the architecture boundaries.

## Acceptance criteria
- [ ] `go build ./cmd/roam` compiles with `CGO_ENABLED=0` and zero warnings.
- [ ] `roam version` and `roam --help` exit 0 and print command help.
- [ ] Unknown subcommands return exit code 2 with a concise error message.
- [ ] `.gitignore` ignores `.obsidian/`, `merge-test/`, `bin/`, and SQLite `*.db*` files.

## Test strategy
Run `go test ./cmd/roam/...` covering CLI argument dispatch and exit codes.
