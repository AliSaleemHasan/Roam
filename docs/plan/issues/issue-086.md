---
id: issue-086
title: Forward uploaded audio clips through SessionEngine to audio adapters
parent: null
branch: issue/issue-086
deps: []
source_tasks: [task-004]
domain: api
---

# issue-086: Forward uploaded audio clips through SessionEngine to audio adapters

## Intent

`POST /api/v1/sessions/{id}/input` with multipart `audio` currently reads the uploaded audio bytes, writes a metadata-only `event.input` row to SQLite, and discards the audio without ever calling `SessionEngine.SendInput(...)`. Wire audio input end-to-end through `agent.Input` → `SessionEngine.SendInput` → `OpenAIAdapter.SendInput` (using the existing `BuildAudioUserMessage`), and return a clear `400` error for adapters/models that do not support audio.

## Inputs

- `internal/agent/provider.go` (`Input`)
- `internal/agent/openai_audio.go` (`AudioInput`, `BuildAudioUserMessage`)
- `internal/agent/openai_provider.go` (`OpenAIAdapter.SendInput`)
- `internal/agent/acp.go` and `internal/agent/pty.go` (`SendInput`)
- `internal/server/handlers_sessions.go` (`postSessionAudioInput`)

## Outputs

- `agent.Input` includes `Audio *AudioInput`.
- `OpenAIAdapter.SendInput` uses `BuildAudioUserMessage(s.supportsAudio, input.Text, *input.Audio)` when `input.Audio != nil` and streams the model response back through the session.
- `ACPAdapter.SendInput` and `PTYAdapter.SendInput` return a clear `AgentError{Kind: ErrorProtocol, Message: "selected model does not support audio input"}` when `input.Audio != nil` and `input.Text == ""`.
- `postSessionAudioInput` calls `h.deps.Engine.SendInput(r.Context(), id, agent.Input{Audio: &agent.AudioInput{Data: data, Format: mimeType}})` before persisting and publishing the `event.input` frame.

## Sub-tasks

1. Add `Audio *AudioInput` to `agent.Input` in `internal/agent/provider.go` and handle it in `OpenAIAdapter.SendInput`, `ACPAdapter.SendInput`, and `PTYAdapter.SendInput`.
2. Update `postSessionAudioInput` in `internal/server/handlers_sessions.go` to call `h.deps.Engine.SendInput(...)` with the uploaded audio bytes and publish the accepted `event.input` frame.
3. Add unit/integration tests proving multipart audio upload reaches an audio-capable OpenAI-compatible test server as `input_audio` and streams back chunks, and returns `400` problem+json for text-only sessions.

## Acceptance criteria

- [ ] Uploading an audio clip to `POST /api/v1/sessions/{id}/input` on an audio-capable session forwards the base64 `input_audio` payload to `OpenAIAdapter` and streams the response.
- [ ] Uploading an audio clip to a non-audio session (e.g., PTY/ACP or text-only OpenAI model) returns `400` RFC 9457 `problem+json` with a clear message instead of silently discarding the audio.
- [ ] Accepted audio uploads persist `event.input` and publish it to `WSHub` (connected feature: `SessionStream` input history).
- [ ] `go test -race -count=1 ./internal/agent/... ./internal/server/...` passes.

## Test strategy

Run `PATH="/home/ash/.local/go/bin:$PATH" go test -race -count=1 ./internal/agent/... ./internal/server/...` with real multipart HTTP requests to `postSessionAudioInput` backed by an `httptest` OpenAI-compatible SSE server and a text-only session.
