---
id: issue-124
title: Persist and broadcast event.input before agent turn dispatch
parent: null
branch: issue/issue-124
deps: []
source_tasks: [task-001]
domain: api
---

# issue-124: Persist and broadcast event.input before agent turn dispatch

## Intent

In `handlers_sessions.go`, `postSessionInput` and `postSessionAudioInput` call `Engine.SendInput(...)` before `appendInputEvent(...)`. Because providers emit `event.chunk` rows synchronously during `SendInput`, agent replies receive lower SQLite IDs and arrive over `/ws` before `event.input`, causing the agent message to appear above the user's message. Persist and broadcast `event.input` after session validation/attachment and immediately before dispatching the prompt to the provider.

## Inputs

- `internal/server/handlers_sessions.go` (`postSessionInput`, `postSessionAudioInput`, `appendInputEvent`).
- `internal/session/engine.go` (`SendInput`, session attach/validation).
- Connected tests: `internal/server/live_fanout_test.go`, `internal/server/stored_input_test.go`, `internal/server/audio_input_forwarding_test.go`, `internal/session/engine_test.go`.

## Outputs

- Updated `internal/session/engine.go` and `internal/server/handlers_sessions.go` so `event.input` is appended to SQLite and broadcast on the WebSocket hub *after* session validation/attachment succeeds and *before* `provider.SendInput` runs (for both text and audio inputs).
- New test `internal/server/input_order_test.go` verifying strict `event.input.id < chunk.id` ordering in both SQLite and live `/ws` delivery, plus zero orphaned `event.input` rows on 404/400/409 failures.

## Sub-tasks

1. Expose a clean pre-dispatch hook or session-ready callback in `internal/session/engine.go` so `postSessionInput` and `postSessionAudioInput` persist and broadcast `event.input` right before `provider.SendInput` executes.
2. Ensure validation/attachment failures (unknown session 404, unconnected agent 400, missing folder / conflict 409) return before `event.input` is written.
3. Add `internal/server/input_order_test.go` locking SQLite ID order, live `/ws` frame order, and error-path non-persistence for both text and audio inputs.

## Acceptance criteria

- [ ] When a provider emits `event.chunk` synchronously during `SendInput`, `POST /api/v1/sessions/{id}/input` (text and audio) persists `event.input` with a strictly lower SQLite `id` than the reply chunk and delivers `event.input` first on an open `/ws` connection. Evidence: `go test -race -count=1 ./internal/server/ -run TestInputOrder`.
- [ ] Validation/attachment failures (`404` unknown session, `400` unconnected agent, `409` missing folder/conflict) do not write any `event.input` row. Evidence: `go test -race -count=1 ./internal/server/ -run TestInputOrder`.
- [ ] All existing `internal/session` and `internal/server` tests (`live_fanout_test.go`, `stored_input_test.go`, `audio_input_forwarding_test.go`, `engine_test.go`) pass without modification. Evidence: `go test -race -count=1 ./internal/session/... ./internal/server/...`.

## Test strategy

Run `go test -race -count=1 ./internal/session/... ./internal/server/...` and `go vet ./...`. New tests live strictly in `internal/server/input_order_test.go`; existing tests are untouched.
