# Roam — ACP Markdown rendering, turn ordering, working presence, and refined accent tokens

## 1. Executive summary and problem statement

Live testing of Roam with ACP agents (`agy`) surfaced four concrete UX bugs:

1. **Markdown lists and links render as raw text on ACP sessions**: `internal/agent/acp.go` emits chunks with `Stream: "agent"` and `Stream: "thought"`, while `web/src/realtime/wsClient.ts` (`readChunkStream`) only accepts `"assistant"` and `"terminal"`, dropping `"agent"` and `"thought"` to `null`. Consequently `SessionStream.tsx` never merges ACP chunks into assistant Markdown turns, and `MarkdownContent.tsx` rejects coding-agent `file://` and relative-path links (`[foo.ts](file:///...)`, `[foo.ts](src/foo.ts)`), leaving ugly raw Markdown or plain text.
2. **Agent replies appear above the user's message**: `postSessionInput` and `postSessionAudioInput` in `internal/server/handlers_sessions.go` call `Engine.SendInput(...)` *before* `appendInputEvent(...)`. Because `SendInput` streams and persists the agent's reply chunks before returning, assistant chunks get lower SQLite event IDs and arrive over WebSocket before `event.input`.
3. **No visible working/thinking feedback while waiting**: Because `event.input` is broadcast only after `SendInput` returns, and because `ResponseMark` misses `"agent"`/`"thought"` streams and in-flight POST latency, users wait in silence without knowing the agent is working.
4. **Monochrome dark surfaces need tasteful, approachable accent color**: Adding clean, token-driven terminal-inspired semantic accents (soft cyan for inline code & links, emerald for active/working status, amber for thinking, soft rose for errors) makes the UI clearer and more pleasant for all users—both technical and non-technical—without visual clutter or code slop.

Non-goals:

- No SQLite schema migration, no new REST endpoints, and no breaking WebSocket frame shape changes.
- No custom ANSI escape parser or garish neon/hacker themes; all accent colors live cleanly in `web/src/theme/tokens.css` with WCAG-AA contrast in both light and dark modes.
- No marketing `site/` redesign.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Persist & broadcast `event.input` before agent reply chunks | Yes | — | Fixes agent message appearing above user message for both text and audio |
| Recognize ACP `stream: "agent"` and `stream: "thought"` in `wsClient.ts` and `SessionStream.tsx` | Yes | — | Makes Markdown lists, links, tables, and code blocks actually render on all ACP sessions (past & new) |
| Render coding-agent `file://` and relative-path Markdown links as clean file chips | Yes | — | Eliminates ugly raw `[name](file:///...)` links in agent lists while remaining XSS-safe |
| Immediate, unmistakable "Working…" / "Thinking…" indicator on prompt submit and during `thought` stream | Yes | — | Users immediately see the agent is working from tap/Enter until reply settles |
| Clean, approachable terminal-inspired semantic color tokens in `tokens.css` | Yes | — | Gentle cyan/emerald/amber/rose cues improve scannability for all users with zero slop |
| Click-to-open file preview drawer for `file://` chips | No | Later | Static styled file chips solve readability cleanly without a new file-read API |
| Expandable full chain-of-thought transcript viewer | No | Later | A calm live "Thinking…" status keeps the chat clean for non-technical users |

## 3. System architecture

Changes span two small, well-bounded seams:

1. **Backend turn-ordering seam (`internal/session/engine.go`, `internal/server/handlers_sessions.go`)**:
   - Before dispatching a validated prompt to the provider (`provider.SendInput`), the session is validated/attached and `event.input` is appended to SQLite and broadcast via the WebSocket hub *first*, so `event.input` always receives a strictly lower SQLite `id` than any `event.chunk` produced by that turn.
   - If session validation/attachment fails (404 unknown session, 400 agent not connected, 409 missing folder/conflict), no `event.input` row is written.
2. **Frontend stream, Markdown, working presence, and theme seam (`web/src/`)**:
   - `web/src/realtime/wsClient.ts`: Extend `ChunkStream` to `"terminal" | "assistant" | "agent" | "thought"` so ACP chunks preserve their stream identity on live frames and historical replay.
   - `web/src/components/MarkdownContent.tsx`: Recognize safe local file references (`file://...` or relative repo paths like `src/foo.ts`, `web/src/App.tsx#L10`) in link tokens and render them as clean, non-navigating monospace file-reference pills (`<code>` with subtle cyan/surface tint and title tooltip) instead of dropping them or showing raw Markdown; keep strict `http:`/`https:`/`mailto:` allowlist for clickable `<a>` links and keep `javascript:`/`data:` blocked as plain text.
   - `web/src/components/SessionStream.tsx` & `web/src/pages/SessionsPanel.tsx` & `web/src/components/VoiceInputBar.tsx`:
     - Merge both `"assistant"` and `"agent"` chunks into assistant `MarkdownContent` turns.
     - Route `"thought"` chunks to a calm live "Thinking…" status (never dumping raw unformatted thought tokens into the chat transcript) and treat `"assistant"`, `"agent"`, `"thought"`, and `"terminal"` as active turn signals.
     - Pass an explicit `pendingSend` boolean from `SessionsPanel` / `VoiceInputBar` so the moment the user taps Send, an unmistakable, calm "Working…" indicator (dot pulse + label, honoring `prefers-reduced-motion`) appears immediately—even before the HTTP POST completes—and transitions to "Thinking…" when `thought` chunks arrive, clearing cleanly once the turn settles or errors.
   - `web/src/theme/tokens.css`: Refine semantic accent tokens (`--color-accent-code`, `--color-status-working`, `--color-status-thinking`, `--color-link`, `--color-danger`, `--color-success`) with approachable, WCAG-AA terminal-inspired tones in both dark and light modes. Zero hardcoded hex colors in components.

Trust boundary: Agent output remains untrusted text. `file://` and relative paths never render as executable `<a href="file://...">` links—they render as inert styled `<span>`/`<code>` pills, and `javascript:`/`data:` schemes stay stripped to plain text.

```mermaid
flowchart LR
  user[Phone composer submit]
  panel[SessionsPanel pendingSend=true]
  api[POST /sessions/id/input]
  store[(SQLite events)]
  hub[WebSocket Hub]
  agent[ACP / OpenAI / PTY provider]
  ws[wsClient ChunkStream: assistant/agent/thought/terminal]
  stream[SessionStream + MarkdownContent + Working indicator]

  user --> panel
  panel --> api
  api -->|"1. validate & append event.input"| store
  store -->|"2. broadcast event.input first"| hub
  api -->|"3. dispatch prompt"| agent
  agent -->|"4. emit event.chunk (agent/thought)"| store
  hub --> ws
  ws --> stream
  panel -. pendingSend .-> stream
```

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Input event ordering | Persist & broadcast `event.input` after session validation/attach and immediately before `provider.SendInput` | Client-side timestamp sorting in React | Server-side SQLite ID ordering is the single source of truth for both live WS and historical replay |
| ACP stream handling | Accept `"agent"` and `"thought"` in `wsClient.ts` `ChunkStream` and treat `"agent"` identically to `"assistant"` in `SessionStream.tsx` | Rewrite `acp.go` to emit `"assistant"` | Handling `"agent"` in `wsClient.ts` fixes **all existing stored sessions in SQLite** immediately without a DB migration |
| Local file links in Markdown | Render `file://` and relative file paths as inert styled monospace pills | Allow `<a href="file://...">` or strip to plain text | Browsers block `file://` navigation from HTTP origins anyway; inert styled pills look clean and are 100% XSS-safe |
| Working / thinking presence | Immediate `pendingSend` + live `thought`/in-flight turn indicator in `SessionStream` | Rely only on `event.input` WS echo | Eliminates the dead gap while POST `/input` and agent startup are in flight |
| Approachable terminal coloring | Pure CSS custom properties in `web/src/theme/tokens.css` mapped to Tailwind `@theme inline` | Per-component hardcoded Tailwind colors or ANSI theme library | Zero runtime cost, zero code slop, instant light/dark parity, WCAG-AA readable for all users |

## 5. Data models

No SQLite schema changes or migrations. Existing `events` rows with `chunk.stream = "agent"` or `"thought"` become readable automatically by `wsClient.ts`.

Client-side type updates:
- `ChunkStream` in `web/src/realtime/wsClient.ts`: `"terminal" | "assistant" | "agent" | "thought"`
- `SessionStreamProps` in `web/src/components/SessionStream.tsx`: adds optional `readonly pendingSend?: boolean`

```mermaid
erDiagram
  SESSIONS ||--o{ EVENTS : has
  EVENTS {
    integer id PK
    text session_id FK
    text kind
    text payload_json
  }
```

## 6. API and event contracts

No new endpoints or changed request/response JSON shapes.
- `POST /api/v1/sessions/{id}/input` (JSON text or multipart audio):
  - Ordering contract: `event.input` is persisted and broadcast over `/ws` *before* any `event.chunk` generated by that turn, so `event.input.id < replyChunk.id` holds strictly in both live WebSocket delivery and replay.
  - Error contract unchanged: unknown session -> `404`, unconnected agent -> `400`, missing folder / concurrent conflict -> `409`, with zero orphaned `event.input` rows on validation/attach failure.
- WebSocket `event.chunk` frame: `chunk.stream` values `"assistant"`, `"agent"`, `"thought"`, and `"terminal"` are preserved by `wsClient.ts`.

## 7. Errors and resilience

- **Prompt POST fails**: `pendingSend` clears immediately in `finally` / `catch`, the error message renders in the composer, and no stuck "Working…" indicator remains.
- **Session paused/failed/completed mid-turn**: Indicator clears immediately when `status` leaves `"running"` and `pendingSend` is `false`, or when `event.error` arrives.
- **Provider fails after `event.input` is recorded**: `event.input` remains in history (reflecting what the user sent), the API returns the typed error (`500`), and the UI clears `pendingSend` and shows the error cleanly.
- **Malformed `file://` or unsafe URLs**: Only `http:`, `https:`, `mailto:` become `<a>`; `javascript:` and `data:` always remain plain text; `file://` and safe relative paths render as inert monospace pills.

## 8. Testing

- **Go unit & contract tests (`go test -race ./internal/session/... ./internal/server/...`)**:
  - New test in `internal/server/input_order_test.go`: verifies that for both text and audio `POST /api/v1/sessions/{id}/input` against a provider that synchronously emits `event.chunk` during `SendInput`, `event.input` is persisted with a strictly lower SQLite `id` than the agent's `event.chunk` AND arrives first on an open `/ws` subscriber; also verifies 404/400/409 failures write zero `event.input` rows.
  - Existing connected tests: `internal/server/live_fanout_test.go`, `stored_input_test.go`, `audio_input_forwarding_test.go`, `internal/session/engine_test.go`.
- **Frontend unit & component tests (`npm --prefix web test`)**:
  - `web/src/realtime/wsClient.frames.test.ts` (new sibling test `wsClient.acpStreams.test.ts`): verifies `"agent"` and `"thought"` streams are parsed and preserved on `event.chunk`.
  - `web/src/components/SessionStream.acp.test.tsx`: verifies ACP `stream: "agent"` chunks merge into one `MarkdownContent` turn (rendering lists, links, code blocks), `stream: "thought"` chunks display as thinking activity without polluting the prose transcript, and `pendingSend` / in-flight turns display a visible Working/Thinking indicator that clears on settle/error.
  - `web/src/components/MarkdownContent.files.test.tsx`: verifies `file://` and relative-path Markdown links render as clean styled file pills (no raw `[name](path)` text, no `<a href="file://...">`), while `javascript:`/`data:` remain plain text.
  - `web/src/theme/tokens.terminal.test.ts`: verifies the approachable terminal-inspired semantic accent tokens in `tokens.css` (light & dark parity, zero retired washes, existing `tokens.test.ts` and `tokens.elevation.test.ts` stay green).
- **Full build & real browser verification (`verify-roam`)**:
  - `make build-pwa` (rebuilds `web/dist`, copies into `internal/webui/dist`, builds `./bin/roam` with `-tags embedweb`).
  - `go test -race ./internal/session/... ./internal/server/...`
  - `.agents/skills/verify-roam/scripts/control-roam.sh web -- build`, `... web -- test`, and `... ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web` capturing desktop & mobile screenshots with zero console/page errors.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Persist and broadcast event.input before agent turn dispatch | — | Fix `handlers_sessions.go` + `engine.go` ordering so user message always precedes agent reply in SQLite and WS |
| task-002 | Preserve ACP agent/thought streams and render file links cleanly | — | Update `wsClient.ts` (`ChunkStream`), `SessionStream.tsx` (merge `"agent"`, handle `"thought"`), and `MarkdownContent.tsx` (file-link chips) |
| task-003 | Show immediate working and thinking indicator on prompt submit | task-002 | Wire `pendingSend` from `VoiceInputBar`/`SessionsPanel` into `SessionStream`, upgrade `ResponseMark` to clear Working/Thinking presence |
| task-004 | Add clean approachable terminal-inspired semantic accent tokens | task-002 | Subtle cyan/emerald/amber/rose tokens in `tokens.css` applied cleanly to inline code, links, working dot, and status cues; rebuild via `make build-pwa` |

## 10. Security and compliance

- `file://` and relative file paths render strictly as inert `<span>`/`<code>` pills—never as `<a href="file://...">`—preventing local-file link quirks and maintaining zero `dangerouslySetInnerHTML`.
- `javascript:` and `data:` link schemes remain blocked as plain text.
- No authn/z, pairing cookie, or secret-handling changes.

## 11. Rollout and operations

- **Build & embed**: Always run `make build-pwa` (not bare `make build`) so `web/dist/` is copied into `internal/webui/dist/` and embedded into `./bin/roam` with `-tags embedweb`.
- **Backward compatibility**: Existing SQLite sessions containing `stream: "agent"` chunks automatically render as formatted Markdown upon reopening with zero migration.
- **Rollback**: Revert commits on `merge/progress-till-now` and run `make build-pwa`.
