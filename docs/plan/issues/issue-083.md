---
id: issue-083
title: Handle input, error, stream, and structured frames in RoamWSClient
parent: null
branch: issue/issue-083
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-083: Handle input, error, stream, and structured frames in RoamWSClient

## Intent

`RoamWSClient` currently drops `event.input` and `event.error` frames and flattens all other events into a single `text` string, losing chunk stream type (`terminal` vs `assistant`), structured `block` fields, `permission` metadata, and `status.state`. Extend `RoamWSClient` and `SessionsPanel` to preserve these fields and support sending client-to-server terminal frames (`terminal.input`, `terminal.resize`) over the existing WebSocket.

## Inputs

- `web/src/realtime/wsClient.ts`
- `web/src/pages/SessionsPanel.tsx`
- `internal/server/ws_hub.go` (server frame schema)

## Outputs

- `ServerEventType` in `web/src/realtime/wsClient.ts` includes `"event.input"` and `"event.error"` alongside `"event.chunk"`, `"event.block"`, `"event.permission"`, `"event.checkpoint"`, and `"event.status"`.
- `AppliedServerEvent` preserves optional typed metadata: `stream` (for `event.chunk`), `block` (kind/title/language/content for `event.block`), `permission` (id/toolName/prompt for `event.permission`), and `statusState` (for `event.status`).
- `RoamWSClient` exposes `sendFrame(payload: Record<string, unknown>): boolean` (for `terminal.input`, `terminal.resize`, and `permission.reply`).
- `SessionsPanel` updates the active session's displayed status when an `event.status` frame arrives.

## Sub-tasks

1. Extend `parseIncomingFrame` and `AppliedServerEvent` in `web/src/realtime/wsClient.ts` to parse `event.input`, `event.error`, chunk `stream`, structured `block`, `permission`, and `status.state` payloads, and add `sendFrame(...)`.
2. Update `SessionsPanel.tsx` to reflect live `event.status` state changes in the active session header and pass the live `RoamWSClient` send helper down to the stream.
3. Add Vitest unit tests covering all 7 event types, malformed frames, dedup/reconnect, and `sendFrame`.

## Acceptance criteria

- [ ] `RoamWSClient` parses and emits `event.input`, `event.error`, `event.chunk` (preserving `stream`), `event.block` (preserving `kind`, `title`, `language`, `content`), `event.permission` (preserving `id`, `prompt`, `tool_name`), `event.checkpoint`, and `event.status` (preserving `state`).
- [ ] `RoamWSClient.sendFrame(...)` sends JSON frames when the socket is open and safely returns `false` when disconnected.
- [ ] `SessionsPanel` updates the visible session status badge when an `event.status` event arrives (connected feature: `SessionList` and active session header).
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.

## Test strategy

Add/extend Vitest tests in `web/src/realtime/` and `web/src/pages/` and run `npm --prefix web test` and `npm --prefix web run build`.
