---
id: issue-084
title: Upgrade PTYAdapter to a universal real-terminal bridge with resize
parent: null
branch: issue/issue-084
deps: []
source_tasks: [task-002]
domain: api
---

# issue-084: Upgrade PTYAdapter to a universal real-terminal bridge with resize

## Intent

`PTYAdapter` currently starts interactive CLI agents in a `0×0` PTY (`nil` winsize), submits prompts with `\n` instead of `\r`, writes `InitialPrompt` at `0ms` before the agent boots, and strips all ANSI bytes in `cmd/roam/up.go`. That breaks every full-screen TUI agent (`grok`, `claude`, `codex`, `opencode`, etc.). Upgrade `PTYAdapter` into a real, uniform terminal bridge with zero per-agent code.

## Inputs

- `internal/agent/pty.go`
- `internal/agent/provider.go` (`Input`, `AgentProvider`)
- `internal/session/engine.go`
- `internal/server/handlers_sessions.go`
- `internal/server/ws_hub.go`
- `cmd/roam/up.go` (`agentProviders`)

## Outputs

- `PTYAdapter.StartSession` starts the PTY with a real default `*pty.Winsize` (`Rows: 32, Cols: 100`) instead of `nil`.
- `PTYAdapter` implements `Resize(ctx context.Context, sessionID string, rows, cols uint16) error` via `pty.Setsize`, exposed through `SessionEngine.Resize(...)`, `POST /api/v1/sessions/{id}/resize`, and WS `terminal.resize` / `terminal.input` frames in `WSHub`.
- `agent.Input` gains `Raw bool`: when `Raw` is true, `PTYAdapter.SendInput` writes raw bytes directly to the PTY without appending a terminator; when `Raw` is false, `writeLine` writes the text followed by `\r` (with a brief pause between text and `\r` so raw-mode TUIs submit rather than inserting a newline).
- `StartSession` waits for initial PTY output + brief settle (capped at 1.5s) before writing `InitialPrompt` so TUIs are ready to receive it.
- `cmd/roam/up.go` sets `StripANSI: false` on `PTYAdapter` so raw terminal escape sequences stream to the frontend terminal emulator (while `PTYAdapter.readLoop` continues running `stripANSIStreaming` internally for `promptRe` permission detection).

## Sub-tasks

1. Update `internal/agent/provider.go` (`Input.Raw`, `PTYResizer` interface) and `internal/agent/pty.go` (default `32×100` winsize, `Resize`, raw vs `\r` submit, initial-prompt readiness wait).
2. Add `SessionEngine.Resize(...)`, `POST /api/v1/sessions/{id}/resize`, and WS `terminal.input` + `terminal.resize` frame handlers in `internal/server/ws_hub.go`, and set `StripANSI: false` in `cmd/roam/up.go`.
3. Add Go tests covering PTY winsize/resize, `\r` vs `Raw` writes, initial-prompt readiness, and real-binary smoke tests against `grok` (PTY) and `agy` (ACP) when present on `PATH`.

## Acceptance criteria

- [ ] `PTYAdapter` starts subprocesses with non-zero default terminal dimensions (`32×100`) and updates them via `POST /api/v1/sessions/{id}/resize` and WS `terminal.resize` (`1..500` bounds enforced).
- [ ] `SendInput` with `Raw: false` submits prompts with `\r`, and `Raw: true` / WS `terminal.input` forwards raw keystrokes (Enter, Esc, Ctrl+C, arrows) directly to the PTY.
- [ ] Real `grok --model <discovered>` started via `PTYAdapter` emits non-empty visible terminal frames (not 0×0 blank output) and responds to submitted input; real `agy acp` via `ACPAdapter` also starts and accepts input without regressions.
- [ ] `go test -race -count=1 ./internal/agent/... ./internal/session/... ./internal/server/... ./cmd/roam/...` passes.

## Test strategy

Run `PATH="/home/ash/.local/go/bin:$PATH" go test -race -count=1 ./internal/agent/... ./internal/session/... ./internal/server/... ./cmd/roam/...`, including real PTY tests and real `grok` / `agy` integration checks when installed on `PATH`.
