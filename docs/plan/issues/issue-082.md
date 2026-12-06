---
id: issue-082
title: Wire SessionEngine and input events into WSHub.Publish
parent: null
branch: issue/issue-082
deps: []
source_tasks: [task-001]
domain: api
---

# issue-082: Wire SessionEngine and input events into WSHub.Publish

## Intent

`WSHub.Publish()` currently has zero callers in production code, so connected WebSocket clients never receive live events after initial connect. Wire persisted events from `EventBatcher` (inside `SessionEngine`) and `POST /api/v1/sessions/{id}/input` directly into `WSHub.Publish` so every live event streams immediately to connected browsers with its real SQLite event ID.

## Inputs

- `internal/session/batcher.go` (`EventBatcher.Flush`)
- `internal/session/engine.go` (`EngineConfig`, `NewSessionEngine`)
- `internal/server/ws_hub.go` (`WSHub.Publish`)
- `internal/server/handlers_sessions.go` (`appendInputEvent`, `APIDeps`)
- `cmd/roam/up.go` (wiring `SessionEngine`, `WSHub`, and `server.MountHandlers`)

## Outputs

- `EventBatcher` accepts an optional post-persist callback (`OnPersisted func([]store.Event)`) invoked with the persisted events returned by `st.AppendEvents` (carrying their assigned SQLite `ID`s).
- `EngineConfig` exposes `OnEventsPersisted func([]store.Event)` (or `SetEventPublisher`) wired in `cmd/roam/up.go` to call `hub.Publish(ev)` for each persisted event.
- `APIDeps` accepts an optional `EventPublisher func(store.Event)` (wired to `hub.Publish` in `cmd/roam/up.go`) so `appendInputEvent` publishes `event.input` to `WSHub` right after persisting.
- Integration test in `cmd/roam/` and `internal/server/` proving that starting a session and sending input streams both `event.input` and live agent `event.chunk`/`event.status` frames over `/ws` without reconnecting.

## Sub-tasks

1. Add `OnPersisted func([]store.Event)` to `EventBatcher` and `EngineConfig` (plus thread-safe setter if needed for startup ordering) so every batch written by `st.AppendEvents` is fanned out with real DB IDs.
2. Add `EventPublisher func(store.Event)` to `server.APIDeps` so `appendInputEvent` publishes persisted `event.input` frames, and wire both publishers to `hub.Publish` in `cmd/roam/up.go`.
3. Add real-SQLite + real-WebSocket integration tests verifying live delivery of `event.chunk`, `event.status`, `event.error`, and `event.input` over `/ws` with `?after=` reconnect continuity.

## Acceptance criteria

- [ ] Starting a session and emitting agent events (`event.chunk`, `event.block`, `event.permission`, `event.status`, `event.error`) pushes those frames live over `/ws` with their persisted SQLite `id`.
- [ ] `POST /api/v1/sessions/{id}/input` publishes the persisted `event.input` frame live to `/ws` subscribers.
- [ ] Reconnecting `/ws?session_id=<id>&after=<last_id>` replays only missed events with no gaps or duplicates (connected feature: `WSHub` ring buffer + SQLite replay).
- [ ] `go test -race -count=1 ./internal/session/... ./internal/server/... ./cmd/roam/...` passes.

## Test strategy

Run `PATH="/home/ash/.local/go/bin:$PATH" go test -race -count=1 ./internal/session/... ./internal/server/... ./cmd/roam/...`, including a new end-to-end WebSocket live-streaming test against a real SQLite store and `httptest` server wired identically to `cmd/roam/up.go`.
