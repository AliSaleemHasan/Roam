---
id: issue-085
title: Render PTY sessions in xterm.js and structured blocks in SessionStream
parent: null
branch: issue/issue-085
deps: [issue-083, issue-084]
source_tasks: [task-003]
domain: ui
---

# issue-085: Render PTY sessions in xterm.js and structured blocks in SessionStream

## Intent

Full-screen TUI agents (`grok`, `claude`, `codex`, `opencode`) emit ANSI cursor positioning and screen updates over PTY, which cannot be read as a flat `<li>` list. Structured agents (`acp`, `openai`) emit markdown/code/diff blocks (`event.block`) that currently render as unformatted strings. Add an embedded `@xterm/xterm` terminal view for `terminal`-stream sessions and mount `RichBlockCard` for structured sessions so **any** agent renders cleanly in `SessionStream`.

## Inputs

- `web/package.json`
- `web/src/components/SessionStream.tsx`
- `web/src/components/RichBlockCard.tsx`
- `web/src/realtime/wsClient.ts` (`AppliedServerEvent`, `sendFrame`)
- `web/src/pages/SessionsPanel.tsx`

## Outputs

- `@xterm/xterm` and `@xterm/addon-fit` added to `web/package.json`.
- New `web/src/components/TerminalView.tsx` that mounts an xterm.js terminal, writes incoming `stream === "terminal"` chunks in order, fits on container resize, sends `terminal.resize` (`rows`, `cols`) and direct keystrokes (`terminal.input`) over `sendFrame`, and falls back gracefully in non-canvas/jsdom environments.
- `SessionStream.tsx` automatically switches to `TerminalView` when the session emits `terminal` chunks (or for PTY protocol agents), and renders structured sessions using `RichBlockCard` for `event.block`, distinct user bubbles for `event.input`, and alert styling for `event.error`.

## Sub-tasks

1. Install `@xterm/xterm` and `@xterm/addon-fit` in `web/` and implement `web/src/components/TerminalView.tsx` with auto-fit resize reporting and direct keyboard passthrough.
2. Update `web/src/components/SessionStream.tsx` and `web/src/pages/SessionsPanel.tsx` to render PTY/terminal streams via `TerminalView` and structured ACP/OpenAI streams with `RichBlockCard`, `event.input`, and `event.error` rows.
3. Add Vitest tests for `TerminalView` and `SessionStream` (both terminal mode and structured block/input/error mode).

## Acceptance criteria

- [ ] PTY sessions (`stream: "terminal"` or `protocol === "pty"`) render inside `TerminalView` with live ANSI rendering, resize reporting (`terminal.resize`), and direct keyboard input (`terminal.input`).
- [ ] Structured sessions (`acp`, `openai`) render `event.block` via `RichBlockCard`, `event.input` as user prompt entries, and `event.error` with visible error styling.
- [ ] Switching between active sessions resets the terminal buffer and replays the newly selected session cleanly (connected feature: `SessionList` switching).
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.

## Test strategy

Run `npm --prefix web test` and `npm --prefix web run build` covering `TerminalView`, `SessionStream`, and `SessionsPanel` switching between PTY and structured sessions.
