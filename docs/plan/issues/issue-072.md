---
id: issue-072
title: Remove forge probing and forge fields from discovery and server
parent: issue-071
branch: issue/issue-071
deps: [issue-070, issue-071]
source_tasks: [task-002]
domain: api
---

# issue-072: Remove forge probing and forge fields from discovery and server

## Intent

`internal/discovery` still spawns `gh`, `glab`, and `tea` subprocesses on every scan, and `internal/server` still serializes unused `forges`, `forge_type`, and `forge_remote` fields. Removing forge probing and API fields speeds up discovery and keeps the HTTP contract lean while preserving backward compatibility with existing `roam.db` files.

## Inputs

- `internal/discovery/probes.go`, `internal/discovery/scanner.go`, `internal/discovery/cache.go`
- `internal/discovery/scanner_test.go`, `internal/discovery/cache_test.go`
- `internal/server/handlers_projects.go`, `internal/server/handlers_test.go`, `internal/server/capabilities_roots_test.go`

## Outputs

- `ForgeStatus`, `knownForges`, `probeForge`, `defaultForgeAuthChecker`, `ForgeAuthChecker`, and `Forges` removed from `internal/discovery/`.
- `Forges`, `capabilityForge`, and `forge_type`/`forge_remote` JSON fields removed from `internal/server/handlers_projects.go`.
- Existing `internal/store/migrations/0001_init.sql` left unchanged so existing `roam.db` files remain compatible.
- Updated discovery and server tests.

## Sub-tasks

1. Remove forge probing types, functions, and struct fields from `internal/discovery/` and update `scanner_test.go` and `cache_test.go`.
2. Remove `Forges`, `capabilityForge`, `ForgeType`, and `ForgeRemote` from `internal/server/handlers_projects.go` and update `handlers_test.go` and `capabilities_roots_test.go`.
3. Run `go test -race ./internal/discovery/... ./internal/server/... ./cmd/roam/...`.

## Acceptance criteria

- [ ] `internal/discovery` no longer probes `gh`, `glab`, or `tea` and has no `ForgeStatus` type.
- [ ] `GET /api/v1/capabilities` returns `agents`, `providers`, `skills`, and `workspace_roots` without a `forges` key.
- [ ] Project JSON responses omit `forge_type` and `forge_remote`, while existing `roam.db` schemas continue to open without error.
- [ ] `go test -race ./internal/discovery/... ./internal/server/... ./cmd/roam/...` passes.

## Test strategy

Run `go test -race ./internal/discovery/... ./internal/server/... ./internal/store/... ./cmd/roam/...`.
