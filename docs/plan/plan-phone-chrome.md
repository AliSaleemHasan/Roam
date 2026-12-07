# Roam — site style on the phone, honest MVP copy, and a thinking presence

## 1. Executive summary and problem statement

The live session loop works, and the public site in `site/` already has the look Roam wants: white and black, ink, quiet gray, a hairline rule, and the system sans. The phone app in `web/` still looks like a second product. It uses a slate canvas, a sky accent, emerald and red washes, uppercase labels, and a stack of rounded cards. The site copy also lags the shipped MVP: it says the phone is structured blocks and not a terminal, and it describes `supports_audio` as transcription. In the session, each assistant chunk is its own row, and a running agent gives the user no sign that it is working until the next token arrives.

This slice makes the phone app wear the site's clothes, updates the site's words to the live MVP, and makes assistant text grow in place with a clear Thinking state. Pairing, the session API, and the websocket frames stay as they are.

Non-goals:

- No new palette, downloaded font, theme toggle, or 3D hero inside the phone app.
- No new websocket event, session status, or adapter behavior.
- No chat bubbles, per-token fade-ins, or a looping spinner.
- No forge, bundled Whisper, or cloud speech claims on the site.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Phone app uses the site tokens and chrome | Yes | — | The slate and sky theme is the thing that reads as generated. |
| Pair, projects, device, and session screens drop the card kit | Yes | — | Same screens, same actions, site materials. |
| Site copy names the live phone: ACP text, CLI terminal, voice, local-model connect | Yes | — | The false "not a terminal" line is already on the page. |
| Assistant chunks grow in one turn | Yes | — | One row per token is what makes the stream feel jumpy. |
| Thinking while `running` and text is quiet | Yes | — | Derived from the status the app already has. |
| A new `event.thinking` frame or model-side reasoning trace | No | Only if a protocol grows one | The client can already tell that the session is running. |
| Theme switcher | No | No | The site follows the system scheme. The app does too. |

## 3. System architecture

The phone app and the static site stay separate builds. The app reads the same color roles the site already defines in `site/src/theme/tokens.css`. Nothing in this slice crosses the daemon boundary.

```mermaid
flowchart LR
  Site["site/ static pages"]
  Tokens["site tokens: ground, ink, quiet, rule"]
  Web["web/ phone app"]
  Stream["SessionStream"]
  Status["existing session status"]

  Tokens --> Site
  Tokens --> Web
  Status --> Stream
  Web --> Stream
```

Trust boundaries stay where they are. The browser still talks only to the local daemon. The site still has no runtime calls. This slice adds no new trust edge.

Visual rules, locked from `site/` and from the frontend and Apple design passes:

- Color is ground `#ffffff` / `#000000`, ink `#1a1a1a` / `#f2f2f2`, quiet `#4d4d4d` / `#b5b5b5`, rule `#767676` / `#8a8a8a`, and the command chip `#1c1c1c` / `#141414`. Accent is ink. Failure and success are sentences, not emerald or red washes. Do not use color alone to mark state.
- Type is the system sans. Large text uses tight tracking. Body stays near zero tracking. No uppercase labels, no colored word inside a heading.
- Wide windows use one top bar: wordmark, text nav, current page by a 2px underline and weight. Narrow windows use that same nav as a bottom bar with a safe area. The current sidebar goes away.
- Buttons match the site: 1px ink border, ink fill for the primary action, about `0.25rem` radius, at least `2.75rem` tall. Press scale `0.97` only inside `prefers-reduced-motion: no-preference`.
- Sections separate by space and a hairline, not by a shared rounded card, a soft shadow, or a tinted pill.
- Motion that is not a press stays off. Assistant text appears in place. Thinking is the word Thinking on a native indeterminate `<progress>`, styled as a static ink rule. No conic spinner and no loop, including under reduced motion. A loop that runs beside the transcript for more than five seconds would need its own pause control, and the site style does not add that chrome.
- `:root` sets `color-scheme: light dark`. Tokens use `light-dark()` with a `prefers-color-scheme` fallback, as the site already does. Borders carry separation so forced colors still show a rule when shadows and fills drop.

Status words, used by the session list, the open session header, and the stream:

| Status | Words |
|---|---|
| `running` | Thinking |
| `waiting_permission` | Waiting for you |
| `paused_resumable` | Paused |
| `completed` | Done |
| `failed` | Failed |

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Color | Copy the site token roles into `web/src/theme/tokens.css` | A second green "paper" palette; keep Tailwind slate and sky | The site file is the source the app was already told to follow. |
| Chrome | Restyle the existing React shell | A new component kit | The screens and tests already exist. This slice is presentation. |
| Thinking signal | Native `<progress>` without a `value`, plus the visible word Thinking | An `aria-live` "Thinking" line; a conic-gradient spinner | A live region is for a status worth interrupting for, not for an interstitial. The progress element is the busy control. A spinner ring is the generated look this slice removes. |
| When Thinking shows | Session status is `running`, and no assistant chunk has arrived for 400ms | A new server event; show it on every frame | The status and the chunks are already on the socket. 400ms keeps the word off while tokens are landing. |
| Stream layout | Coalesce consecutive assistant chunks into one row before the virtualizer | One virtual row per chunk | The row key stays on the first chunk id, so later tokens update the same text. |

## 5. Data models

No new stored entity and no migration. A session still has the five statuses in `internal/agent/provider.go`. Events stay `event.chunk`, `event.block`, `event.permission`, `event.checkpoint`, `event.status`, `event.input`, and `event.error`.

```mermaid
erDiagram
  SESSIONS ||--o{ EVENTS : emits
  SESSIONS {
    string id
    string status
  }
  EVENTS {
    int id
    string kind
    string payload_json
  }
```

Thinking is derived in the browser. It is not written to SQLite. There is no new index, no pagination change, and no cache policy change. The virtualizer still follows the end of the list. Coalesced rows measure once per group, not once per token.

## 6. API and event contracts

No new HTTP route and no new frame field.

The client already receives:

- `event.status` with `statusState` set to one of `running`, `waiting_permission`, `paused_resumable`, `completed`, `failed`.
- `event.chunk` with `stream` of `assistant` or `terminal`, and `text`.
- `event.input`, `event.block`, `event.permission`, `event.checkpoint`, `event.error` as they are today.

Auth on those frames is unchanged: paired device cookie or Tailscale WhoIs, plus the origin allowlist. There is no new write, so there is no new idempotency key. Errors stay the existing problem documents. The site gains no endpoint.

Client rules on top of those frames:

- Consecutive `event.chunk` rows with `stream: "assistant"` render as one string, in order.
- A `terminal` chunk still feeds `TerminalView`. Coalescing must not join terminal bytes into the assistant paragraph.
- Thinking is shown only while the displayed status is `running` and the last assistant chunk is missing or older than 400ms.
- `waiting_permission`, `paused_resumable`, `completed`, and `failed` hide the progress element. The permission card, the handoff panel, and the error alert stay the controls for those states.

## 7. Errors and resilience

Websocket reconnect, replay, and the session stop path do not change. If the socket drops while status is still `running`, Thinking stays, because the client has not been told the agent stopped. A failed session hides Thinking and keeps the existing `role="alert"` text. Thinking never replaces an error sentence.

The 400ms gap is local. It does not retry a request. Clearing it is synchronous when a chunk arrives or the status leaves `running`. Reduced motion does not change the timer. It only keeps the progress rule from animating.

The site remains a static build. A copy change cannot throw at runtime.

## 8. Testing

Pyramid for this slice: Vitest on the token source, the shell, the status words, the coalesced turn, and the progress element; the existing site node tests; then the verify-roam web, site, and UI drivers. No new Go test. Adapter tests stay untouched.

| Behavior | Surface | Command and evidence | Connected feature and its check |
|---|---|---|---|
| Tokens match the site and drop slate, sky, emerald, and red-wash hex values | `web/src/theme/tokens.css` | `npm test` in `web/`. A new test reads the file and asserts the site hex values are present and `#0284c7`, `#38bdf8`, `#0f172a`, `#f8fafc`, `#047857`, and `#b91c1c` are absent. | Pair, projects, sessions, and device all read these variables. Existing Vitest files for those screens still pass with no API change. |
| Shell is a top bar when wide and a bottom bar when narrow; current item is underline and weight | `web/src/App.tsx` | `npm test` in `web/`. Assert the primary nav has no uppercase wordmark, the current item is not `text-accent`, and the nav is not a `md:flex-col` sidebar. | Section state still comes from `useAppSession`. Switching Sessions, Projects, and Device still renders `HomePage` for that section. |
| Pair, projects, and device lose the card kit; actions stay | `PairPage`, `ProjectsPanel`, `HomePage` | Existing `web` Vitest for pair and projects passes. Primary actions still use a button whose accessible name is unchanged. | Pairing submit, project path checks, and the device page still run their current tests. Empty copy is not rewritten. |
| Session list, header, form, and connect card use the status words and the ink button | `SessionList`, `SessionsPanel`, `NewSessionForm`, `ConnectProviderCard` | Update `SessionList.test.tsx`, which today expects the raw strings `running` and `waiting_permission`, to expect `Thinking` and `Waiting for you`. `npm test` in `web/`. | Start session, stop, rescan, and connect still hit the same handlers. `SessionsPanel.controls.test.tsx` keeps those posts. |
| Permission, diff, handoff, voice, and rich blocks keep their actions | Those components | Existing Vitest for permission, handoff, voice, and rich blocks passes after the class change. | Allow and deny still post once. Voice send and listen states stay. Diff still opens from the Diff button. Handoff still submits the picked model. |
| Site copy matches the live MVP | `site/index.html`, `site/providers/index.html`, `site/tests/` | `npm test` in `site/`. Keep the current assertions for single binary, tsnet, cross-model, checkpoint, agent, LLM, voice, MCP, mobile, diff card, download, `roam up`, QR, and Tailscale. Add assertions that the overview mentions a terminal for a CLI session and a scan or connect for a local model, and that it does not say the phone is not a terminal. `supports_audio` must not say "transcribe". The no-forge test still passes. | Security and Providers pages keep their YAML samples. The air-gap test still fails the build if a runtime network call appears. |
| Assistant chunks grow as one turn | `SessionStream` structured path | New Vitest: two assistant chunks `Hello ` and `roam` render as one row whose text is `Hello roam`. A terminal chunk still selects `TerminalView` and is not merged into that paragraph. | Replay order stays the event id order. The terminal test in `SessionStream.terminal.test.tsx` still passes. |
| Thinking shows and hides | `SessionStream` plus the status prop from `SessionsPanel` | New Vitest with fake timers. `running` and no chunk: a `progress` named Thinking. A chunk younger than 400ms hides it. After 400ms of quiet while still `running`, it returns. `waiting_permission` hides it and the permission card in `SessionsPanel` remains. `failed` hides it and the alert text remains. `prefers-reduced-motion: reduce` does not add an animation. PTY mode keeps `TerminalView` and puts the progress outside it. | Voice, diff, and handoff are the neighbors on that screen. Their existing tests still pass. The header uses the same status words as the list. |

Evidence for the slice, after the unit tests are green:

- `.agents/skills/verify-roam/scripts/control-roam.sh web --evidence "$ROAM_VERIFY_EVIDENCE/site-style/web-test.txt" -- test`
- `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/site-style/site-test.txt" -- test`
- `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/site-style/ui" -- all` for the phone app and the site at 390 and 1280.

What v1 of this slice does not test: a live model producing tokens, Tailscale pairing on a phone, and forced-colors in a real Windows session. The unit tests lock the markup and the media-query branch instead.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Web tokens follow the site | — | Replace slate, sky, emerald, and red-wash tokens. No screen markup yet. |
| task-002 | App shell follows the site chrome | task-001 | Top bar when wide, bottom bar when narrow, underline on the current page. |
| task-003 | Restyle pair, projects, and device | task-002 | Drop the card kit. Keep every action and empty sentence. |
| task-004 | Restyle session screens and controls | task-002 | Status words, ink buttons, permission, diff, handoff, voice. |
| task-005 | Site copy matches the live MVP | — | Words only. The site look stays. |
| task-006 | Assistant text grows in one turn | task-004 | Coalesce assistant chunks. Leave the PTY view alone. |
| task-007 | Show Thinking while the agent works | task-006 | Native progress, 400ms quiet gap, no spinner. |

## 10. Security and compliance

No new data class, secret, or endpoint. Session text still stays on the machine. The site stays air-gapped: no font request, no analytics, no runtime fetch. Visible labels do not include tokens, hostnames, or keychain names.

Out of scope: authz changes, content security policy changes, and any new third-party script. Forced colors are a presentation fallback, not a security control.

## 11. Rollout and operations

Land on `merge/progress-till-now`. Do not merge to `main`.

The phone app is embedded. After the web build, `make build-pwa` copies `web/dist` into `internal/webui/dist` so an already-built `roam` binary serves the new screen. The site ships by its existing static build. There is no flag and no migration.

Rollback is reverting this branch and rebuilding the PWA and the site. Logs and metrics do not change.
