---
id: issue-028
title: Implement WebSocket pub/sub hub, 500-event ring buffer, and replay
parent: issue-026
branch: issue/issue-026
deps: [issue-027]
source_tasks: [task-012]
domain: api
---

# issue-028: Implement WebSocket pub/sub hub, 500-event ring buffer, and replay

## Intent
Deliver fast, resilient realtime streaming over `coder/websocket` (`GET /ws?session_id=<id>&after=<last_event_id>`) with an in-memory 500-event ring buffer, SQLite fallback replay, and non-blocking backpressure control.

## Inputs
- `issue-027` (`internal/server/handlers_sessions.go`)

## Outputs
- `internal/server/ws_hub.go`, `internal/server/ringbuffer.go`

## Sub-tasks
1. Implement per-session in-memory 500-event ring buffer so hot reconnects (`after=<id>` within window) replay in `<1ms`, falling back to `Store.ListEventsAfter` for older cursors.
2. Implement `WSHub` (`coder/websocket`) enforcing `WhoIs`, device cookie, and strict `Origin` check on upgrade, with 256-frame non-blocking per-client queues and `resync.required` fallback on slow clients.
3. Support bidirectional client frames (`ping` -> `pong`, `permission.reply` -> `SessionEngine.ResolvePermission`).

## Acceptance criteria
- [ ] Reconnecting with `after=<last_event_id>` replays only missed events in exact order from RAM ring buffer or SQLite.
- [ ] A stalled client never blocks fast agent broadcasts and receives `resync.required` when its queue overflows.
- [ ] WS upgrade with mismatched `Origin` or missing cookie fails with `403`/`401`.

## Test strategy
WebSocket integration tests with `go test -race ./internal/server/...` testing reconnect catch-up, backpressure drop/resync, and `permission.reply`.
