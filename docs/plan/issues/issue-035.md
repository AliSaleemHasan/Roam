---
id: issue-035
title: Wire roam up, devices, provider, agent CLI commands, and QR print
parent: issue-034
branch: issue/issue-034
deps: [issue-034]
source_tasks: [task-015]
domain: infra
---

# issue-035: Wire roam up, devices, provider, agent CLI commands, and QR print

## Intent
Connect every subsystem inside `cmd/roam` so running `roam up` executes auto-discovery, boots `tsnet` (or dev `--lan`), prints a scannable terminal QR pairing code, and exposes clean management subcommands.

## Inputs
- `issue-034` (`internal/webui/`), `issue-015` (`internal/transport/`), `issue-014` (`internal/discovery/`)

## Outputs
- `cmd/roam/up.go`, `cmd/roam/devices.go`, `cmd/roam/manage.go`, `cmd/roam/qr.go`

## Sub-tasks
1. Wire `roam up` (`--lan`, `--no-pair`, `--owner`, `--worktree=false`, `--dev-web-proxy`) running migrations, first-run auto-discovery, hourly retention ticker, graceful `SIGINT`/`SIGTERM` shutdown, and ASCII/UTF-8 terminal QR code printing.
2. Implement `roam devices list`, `roam devices revoke <id>`, `roam status`, and `roam project move <id> <new-path>`.
3. Implement `roam provider add` and `roam agent add` interactive local helpers that test connectivity and write clean entries into `~/.roam/providers.yaml` or `agents.yaml`.

## Acceptance criteria
- [ ] `roam up --lan` starts cleanly in < 1s, prints a valid QR URL (`/pair?code=...`), and shuts down cleanly on `SIGINT` flushing active checkpoints.
- [ ] `roam devices list` and `roam devices revoke <id>` immediately invalidate the revoked device's cookie.
- [ ] `--no-pair` skips QR generation and disables `/api/v1/pair`.

## Test strategy
CLI integration tests in `cmd/roam/` verifying `roam up --lan` boot/shutdown, `--no-pair`, device revocation, and config write helpers in `t.TempDir()`.
