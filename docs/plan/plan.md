# Roam — Full Working MVP (Live Streaming, Universal Agent Bridge, Voice & Session Controls)

## 1. Executive summary and problem statement

Roam's backend API, discovery, pairing, and project management work, but the live session loop is broken in four ways that prevent a usable MVP: (1) `WSHub.Publish()` is never called in production, so the browser never receives live agent output over WebSocket; (2) `PTYAdapter` spawns interactive CLI agents in a `0×0` PTY with `\n` line endings, 0ms initial prompt writes, and naive ANSI stripping, which breaks full-screen TUI agents like `grok`, `claude`, and `codex`; (3) `POST /api/v1/sessions/{id}/input` discards uploaded audio bytes instead of forwarding them to the agent, and `VoiceInputBar` lacks clear send/listening feedback; and (4) `PermissionCard`, `HandoffModal`, `DiffDrawer`, and `RichBlockCard` exist as isolated components but are never mounted in `SessionsPanel`.

We will ship the complete working MVP where Roam remains a thin, uniform bridge to **any** agent using only its three generic protocols (`acp`, `pty`, `openai`) — with **zero per-agent connectors or special-case code**.

Non-goals:
- No per-agent adapters, custom CLI parsers, or agent-specific flags (e.g., no `grok`-only or `claude`-only adapter code).
- No cloud relay, multi-tenant auth, or remote transcription service; voice uses browser Web Speech dictation for text models and direct `input_audio` forwarding for audio-capable OpenAI-compatible models.
- No git forge/PR integration (already removed).
- No redesign of pairing, project discovery, or storage schema.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Live WebSocket streaming (`chunk`, `block`, `permission`, `checkpoint`, `status`, `error`, `input`) | Yes | — | Core requirement: frontend must receive live agent output and status transitions. |
| Universal PTY bridge (real winsize, resize, `\r` submit, raw keystrokes, `@xterm/xterm` view) | Yes | — | Makes every interactive CLI/TUI agent (`grok`, `claude`, `codex`, `opencode`, `aider`) work identically with zero per-agent code. |
| Universal ACP bridge (`ACPAdapter` verified live on `agy acp`) | Yes | — | Structured JSON-RPC bridge for any ACP-speaking agent. |
| Voice commands (Web Speech dictation + multipart audio forwarding to audio-capable models) | Yes | Local Whisper STT fallback | Covers voice-to-text for all CLI agents and native audio for audio models without adding heavy native ML binaries. |
| Mounted session controls (`PermissionCard`, `HandoffModal`, `DiffDrawer`, `RichBlockCard`) | Yes | — | Components already exist and are required for real interactive coding sessions. |
| Multi-pane / split terminal tabs | No | Yes | Single active session stream + switcher is sufficient for MVP. |

## 3. System architecture

Roam runs as a single local Go daemon (`roam up`) serving the embedded React PWA over HTTP/WebSocket and bridging sessions to local CLI agents or OpenAI-compatible HTTP endpoints through three uniform adapters:

```mermaid
flowchart LR
  Browser["Browser PWA (SessionsPanel / VoiceInputBar / TerminalView)"]
  API["HTTP API (/api/v1/sessions/*)"]
  WS["WSHub (/ws?session_id=...)"]
  Engine["SessionEngine + EventBatcher"]
  Store["SQLite Store"]
  ACP["ACPAdapter (any ACP CLI)"]
  PTY["PTYAdapter (any TUI/CLI via real PTY)"]
  OAI["OpenAIAdapter (any OpenAI-compatible API)"]

  Browser -->|"POST input / audio / resize / permission / stop"| API
  Browser <-->|"Live JSON frames + terminal input/resize"| WS
  API --> Engine
  API -->|"event.input"| Store
  API -->|"Publish(event.input)"| WS
  Engine -->|"Persist batch -> Publish(persisted)"| Store
  Store -->|"Assigned event IDs"| WS
  Engine --> ACP
  Engine --> PTY
  Engine --> OAI
```

Trust boundaries:
- **Browser ↔ Local Daemon**: Authenticated via Tailscale WhoIs or paired device cookie + origin allowlist on both HTTP and `/ws`.
- **Daemon ↔ Local Agent Subprocesses**: Isolated env allowlist (`PATH`, `HOME`, `TMPDIR`, `TERM`, `LANG` + configured allowlist), session workdir scoping, process-group signaling on stop.
- **Daemon ↔ SQLite**: Single local database under `~/.config/roam/` (or `XDG_CONFIG_HOME`).

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Backend event fan-out | Post-persist callback from `EventBatcher` + `handlers_sessions` to `WSHub.Publish` | Polling SQLite from `WSHub`; separate pubsub broker | Reuses existing `WSHub` ring buffer and guarantees every broadcast event carries its real SQLite `ID` for seamless `?after=` replay. |
| Interactive CLI/TUI bridge | Real PTY (`creack/pty` with `32×100` default + `TIOCSWINSZ` resize, raw stream) + `@xterm/xterm` + `@xterm/addon-fit` | Per-agent headless flags (`grok --print`, `claude -p`, etc.); regex ANSI stripping | Zero per-agent code; works identically for `grok`, `claude`, `codex`, `opencode`, `aider`, or any future CLI/TUI. |
| Voice commands | Browser `SpeechRecognition` for text agents + `agent.Input.Audio` forwarding to `OpenAIAdapter` | Bundling local Whisper binary | Zero new backend binary dependencies; reuses already-built `recorder.ts` and `BuildAudioUserMessage`. |
| Session UI controls | Mount existing `PermissionCard`, `HandoffModal`, `DiffDrawer`, `RichBlockCard` in `SessionsPanel` / `SessionStream` | Rewriting new UI panels | Components are already built, styled, and unit-tested. |

## 5. Data models

No SQLite schema migrations are required. Existing `events` table (`id`, `session_id`, `seq`, `kind`, `payload_json`, `created_at`) already stores `event.chunk`, `event.block`, `event.permission`, `event.checkpoint`, `event.status`, `event.error`, and `event.input`.

```mermaid
erDiagram
  PROJECTS ||--o{ SESSIONS : has
  SESSIONS ||--o{ EVENTS : emits
  SESSIONS ||--o{ CHECKPOINTS : saves
  SESSIONS ||--o{ PERMISSION_PROMPTS : requests
```

In-memory domain extensions:
- `agent.Input`: `{ Text string, Raw bool, Audio *AudioInput }`
- `agent.PTYResizer` optional interface on `AgentProvider`: `Resize(ctx context.Context, sessionID string, rows, cols uint16) error`

## 6. API and event contracts

- `POST /api/v1/sessions/{id}/input` (JSON `{ "text": string, "raw"?: boolean }` or `multipart/form-data` `audio` file):
  - Auth: paired device cookie / WhoIs.
  - Text/raw: forwards `agent.Input{Text, Raw}` to `SessionEngine.SendInput`, persists `event.input` (for non-raw prompts), publishes to `WSHub`, returns `202 { "accepted_event_id": number }`.
  - Audio: forwards `agent.Input{Audio: &AudioInput{Data, Format}}` to `SessionEngine.SendInput`, persists `event.input`, publishes to `WSHub`, returns `202 { "accepted_event_id": number }`. Returns `400` RFC 9457 `problem+json` if the model/adapter does not support audio.
- `POST /api/v1/sessions/{id}/resize` (JSON `{ "rows": number, "cols": number }`):
  - Auth: paired device cookie / WhoIs.
  - Resizes active PTY session (`1 <= rows <= 500`, `1 <= cols <= 500`). Returns `204 No Content` (or no-op `204` for non-PTY sessions).
- `GET /ws?session_id={id}&after={event_id}`:
  - Server → Client frames: `{ "type": "event.chunk" | "event.block" | "event.permission" | "event.checkpoint" | "event.status" | "event.error" | "event.input", "id": number, "session_id": string, "<kind>": <payload> }` and `{ "type": "resync.required" }`.
  - Client → Server frames: `ping`, `permission.reply`, `terminal.input` (`{ "type": "terminal.input", "data": string }`), `terminal.resize` (`{ "type": "terminal.resize", "rows": number, "cols": number }`).

## 7. Errors and resilience

- **WS backpressure / reconnect**: `WSHub` keeps a 256-frame per-client buffer and sends `resync.required` on overflow; `RoamWSClient` reconnects with exponential backoff and `?after=<lastEventId>` so no persisted events are lost.
- **PTY startup timing**: `PTYAdapter.StartSession` waits for initial PTY output + brief settle (capped at 1.5s) before writing `InitialPrompt`, preventing dropped prompts on slow-starting TUIs without blocking forever on silent programs.
- **Audio unsupported**: Models/adapters that do not support raw audio return a clear `400` problem detail surfaced inline in `VoiceInputBar` instead of silently dropping the clip.
- **Browser speech unsupported**: If `SpeechRecognition` is unavailable, `VoiceInputBar` shows a clear inline message and focuses the text composer rather than failing silently.

## 8. Testing

Testing pyramid (strictly real binaries/browsers — no fake substitutes for live verification):
- **Go unit & integration (`go test -race -count=1 ./...`)**:
  - `EventBatcher` → `WSHub.Publish` live delivery with real SQLite store and real `httptest` WebSocket client (`internal/server`, `internal/session`, `cmd/roam`).
  - `PTYAdapter` real PTY tests (`winsize`, `Resize`, `\r` submission, `Raw` keystrokes, `InitialPrompt` readiness) + real `grok` PTY and real `agy` ACP round-trip tests when binaries are on `PATH`.
  - `postSessionAudioInput` → `SessionEngine.SendInput` → `OpenAIAdapter` audio forwarding + rejection on text-only adapters.
- **Frontend unit (`npm --prefix web test`)**:
  - `wsClient.ts` parsing `event.input`, `event.error`, `event.chunk` (`stream: "terminal"` vs `"assistant"`), `event.block`, `event.permission`, `event.status`.
  - `SessionStream` / `TerminalView`, `VoiceInputBar` (clear on send, listening indicator, speech fallback, audio upload error), and `SessionsPanel` mounting `PermissionCard`, `HandoffModal`, and `DiffDrawer`.
- **Real-daemon browser E2E (`.agents/skills/verify-roam/scripts/control-roam.sh ui -- all`)**:
  - Runs real `./bin/roam up --lan` (built with `make build-pwa`) and real headless Chromium across desktop (1440×900) and mobile (390×844):
    - Connected features verified together: Projects (git + non-git), Sessions (`grok` PTY live terminal output + sending prompt + receiving live response; `agy` ACP live prompt + streamed response), VoiceInputBar (composer send/clear + voice UI + multipart audio endpoint), Permission/Handoff/Diff controls, and Device tab.
    - Evidence: passing Playwright/Chromium script exit 0, zero console/page errors, and visually inspected desktop + mobile screenshots under `/tmp/roam-verify-*`.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Wire live event fan-out to WSHub and update WS client event handling | — | Connects `EventBatcher` & `postSessionInput` to `WSHub.Publish`; updates `RoamWSClient` for `event.input`, `event.error`, `stream`, and structured payloads. |
| task-002 | Upgrade PTYAdapter to a universal real-terminal bridge with resize and raw input | — | Real default `32×100` winsize, `Resize` API/WS frame, `\r` prompt submit, `Raw` keystrokes, initial-prompt readiness, raw terminal stream (`StripANSI: false`). |
| task-003 | Add embedded xterm.js terminal view and RichBlockCard rendering in SessionStream | task-001, task-002 | `@xterm/xterm` + `@xterm/addon-fit` for `terminal`-stream sessions; `RichBlockCard`, `event.input`, and `event.error` rendering for structured sessions. |
| task-004 | Wire end-to-end voice commands (audio upload forwarding and speech dictation UX) | — | Add `Input.Audio`, forward multipart audio through `SessionEngine` to `OpenAIAdapter`, polish `VoiceInputBar` send-clear & dictation states. |
| task-005 | Mount PermissionCard, HandoffModal, and DiffDrawer in SessionsPanel | task-001 | Wire live permissions, session resume/handoff, and git diff drawer into `SessionsPanel`. |
| task-006 | Rebuild embedded PWA and verify full MVP live with real grok, agy, voice, and UI E2E | task-003, task-004, task-005 | `make build-pwa` + `control-roam.sh ui -- all` proving live send/receive on real `grok` (PTY) and `agy` (ACP), voice flows, and controls. |

## 10. Security and compliance

- All new endpoints (`POST /api/v1/sessions/{id}/resize`) and WS frames (`terminal.input`, `terminal.resize`) inherit existing WhoIs + paired device cookie + Origin checks.
- Resize bounds (`1..500` rows/cols) validated server-side to prevent malformed ioctl calls.
- Uploaded audio clips remain bounded by `DefaultMaxMultipartBodyBytes` and validated for `audio/*` MIME types; no audio is written to tracked files.
- Out-of-scope: multi-user RBAC, internet-exposed TLS termination without Tailscale.

## 11. Rollout and operations

- Build: `make build-pwa` compiles `web/dist` and embeds it into `./bin/roam` (`-tags embedweb`).
- Run: `./bin/roam up --lan` (or Tailscale default).
- Rollback: standard git revert on `merge/progress-till-now`; no destructive DB migrations.
