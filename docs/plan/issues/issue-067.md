---
id: issue-067
title: Support live catalog and provider reload in server and engine
parent: null
branch: issue/issue-067
deps: [issue-066]
source_tasks: [task-002]
domain: api
---

# issue-067: Support live catalog and provider reload in server and engine

## Intent

`apiHandlers` reads startup-only `Agents` and `Providers` slices and `SessionEngine` holds a static provider map, which forces users to restart `roam up` whenever they rescan or connect a new model server. Introducing a thread-safe live catalog and `SessionEngine.SetProviders` lets runtime updates take effect immediately.

## Inputs

- `internal/server/handlers_projects.go` (`APIDeps`, `apiHandlers`, `getCapabilities`, `configuredModels`)
- `internal/server/handlers_sessions.go` (`rejectUnprovidedModel`)
- `internal/session/engine.go` (`SessionEngine`, `EngineConfig`)
- `cmd/roam/up.go` (`serveUp`, `sessionProviders`)

## Outputs

- `LiveCatalog` (or thread-safe catalog holder on `APIDeps`) guarding `Agents`, `Providers`, `Skills`, and `Forges` under an `sync.RWMutex` with `Snapshot()` and `Update(...)` methods.
- `SessionEngine.SetProviders(providers map[string]agent.AgentProvider)` guarded by a mutex so newly added or refreshed providers can start sessions immediately without breaking active sessions.
- `getCapabilities` and `rejectUnprovidedModel` reading from the live catalog snapshot; existing `APIDeps` slice fields remain supported as initial seed values so existing tests keep passing unchanged.

## Sub-tasks

1. Add a mutex-protected `LiveCatalog` type in `internal/server/` and wire `APIDeps`, `getCapabilities`, and `rejectUnprovidedModel` to read snapshots from it (falling back to static `APIDeps` slices when `Catalog` is nil).
2. Protect `SessionEngine.providers` with an `RWMutex` and add `SetProviders` in `internal/session/engine.go`, cloning the map on set.
3. Wire `LiveCatalog` in `cmd/roam/up.go` and add concurrent read/update unit tests in `internal/server/` and `internal/session/`.

## Acceptance criteria

- [ ] Updating `LiveCatalog` immediately changes the response of `GET /api/v1/capabilities` and the model validation in `POST /api/v1/sessions` and `handoff`.
- [ ] Calling `SessionEngine.SetProviders` makes newly added providers immediately usable for `Create` without interrupting existing sessions.
- [ ] Existing server and session tests pass without requiring changes to static `APIDeps` setup.
- [ ] `go test -race ./internal/server/... ./internal/session/...` passes.

## Test strategy

Add concurrent read/update tests under `-race` in `internal/server/` and `internal/session/`, then run `go test -race ./internal/server/... ./internal/session/...`.
