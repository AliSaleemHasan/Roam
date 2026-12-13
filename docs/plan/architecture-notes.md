# Architecture notes

## Decisions

- This drill is only the `roam up` error text. The v0.1 product plan is kept at `docs/plan/plan-v0.1.md`.
- Every user-visible `roam up` error keeps the failure and adds one next action. No auth keys, pairing tokens, or account emails in the hint.
- Missing owner address: tell the user to pass `--owner` with the Tailscale login from the admin console, not the machine name.
- Listen address `:443` with an empty host: say the listener is inside the tailnet, and that phone-on-Wi-Fi testing is `roam up --lan --bind-lan`.
- Upstream `tsnet` HTTPS failure: name MagicDNS and HTTPS Certificates on the tailnet DNS page. A Let's Encrypt duplicate-certificate refusal says to wait, not to request again.
- One task, `task-001`, implemented on `merge/progress-till-now`. Do not merge to `main`.

## Pairing-code drill

- The active plan is the missing pairing code. The error-guidance plan is kept at `docs/plan/plan-up-errors.md`.
- The pair page reads only `location.search` `code`. The file server does not strip the query. A path token is invisible to the page.
- Measured with `rsc.io/qr` v0.2.0: an 81-byte level-M pair URL is 37 modules, 90 columns with the `██` renderer and a 4-module quiet zone.
- Ship `/pair/<token>`, still accept `?code=`, and draw a half-block QR of at most 80 columns.
- Do not edit the owner-mismatch guide test. Do not invent a tailnet hostname. Do not merge to `main`.

## App shell drill

- The internal web app in `web/` should look like the site, not like a second product.
- The site tokens in `site/src/theme/tokens.css` are the colors: white and black, ink, quiet gray, hairline rule. No slate canvas and no sky accent.
- The site chrome is the template: wordmark, text nav with an underline on the current page, ink primary button, system font. The marketing 3D phone stays on the site.
- The phone is the main screen. A narrow window keeps one bottom nav with a safe area. A wide window uses the same nav as a top bar.
- Pairing, sessions, and the API stay as they are. This slice is presentation.
- Do not merge to `main`.

## Workspace-root drill

- A new install has no `~/.roam/config.yaml`, so every project path is rejected with "no workspace roots configured".
- `roam init` writes that file. The default root is the current directory. `roam init --root <path>` sets another existing directory. An existing file is left as it is.
- `roam up` still starts, and it prints that the user should run `roam init` when the list is empty.
- The site Start section shows `roam init` and a `config.yaml` example. A project path must be inside one of those roots.
- The phone form does not submit when no root is configured, and it rejects a path that is not inside a shown root. The server check stays.
- Do not merge to `main`.

## Cross-platform workspace root

- `roam init` must not assume Linux and must not use the current directory as the default root.
- On a terminal it asks for a folder. The suggestion is a `code` directory inside the home directory from `os.UserHomeDir`, joined with `filepath.Join`, so macOS, Windows, and Linux each get their own path.
- Enter accepts the suggestion. A typed path is the user's choice. A missing chosen directory is created only when its parent exists.
- `--root` stays non-interactive and does not create a missing directory.
- Without a terminal and without `--root`, init writes nothing and tells the user to pass `--root` or run it in a terminal.
- The site must not show `/home/you/code` as the path. It says the command asks, and the suggestion is inside the home directory.
- Do not merge to `main`.

## Install and home-directory wording

- The public install step must not be `curl | sh`. Windows cannot run that. The release already publishes a Windows zip and Unix tar.gz archives.
- The site shows the latest release page and names the archive for Windows, macOS, and Linux. It does not pipe a script into a shell.
- User-facing text must not say `~/.roam`. The directory is `.roam` inside the home directory, which the program already resolves with `os.UserHomeDir`.
- PTY agents and the Makefile stay out of this slice. They are not the install instructions.
- Do not merge to `main`.

## Session agent and model pickers

- The install-and-home plan is kept at `docs/plan/plan-install-home.md`.
- The session Agent and Model controls are dropdowns. The user cannot type an agent id or a model id.
- A session agent is a configured agent, or a configured provider whose id is not already an agent.
- The model list is the models that entry provides. An agent's own `models` win. If the agent lists none and a provider has the same id, that provider's models are the list. A provider-only entry uses its own models. Models from other providers are not offered.
- Create and handoff reject a model that is not in that configured list. An id that is not in the configured catalog still follows the existing engine check, so test doubles keep working.
- An empty catalog or an empty model list disables the controls and the submit button. There is no text fallback.
- Do not merge to `main`.

## Auto-discovery and guided setup on roam up

- The session-pickers plan is kept at `docs/plan/plan-session-pickers.md`.
- Every `roam up` runs a bounded discovery scan (local OpenAI-compatible servers Ollama and LM Studio, plus known CLI agents on `PATH`), merges with existing `agents.yaml`/`providers.yaml` without overwriting user overrides, persists the merged YAML atomically, and wires the result into both `GET /api/v1/capabilities` and `SessionEngine`.
- Do not build per-agent model scrapers (no custom flags/parsers per CLI like `agy`, `grok`, `cursor`, `claude`, etc.). Instead, query exact model lists generically via the standard ACP handshake (`session/new` `models.availableModels`) and OpenAI `GET /v1/models`, and select the chosen model via ACP `session/set_model`. Do not invent a synthetic `"default"` model placeholder.
- Existing local providers whose `base_url` matches a live discovered local server refresh their `models` list when the probe returns non-empty models, while preserving all other user-configured fields.
- When nothing is auto-detected (or the user wants another local/remote OpenAI-compatible server), non-technical users can tap "Scan again" or use a guided preset card (Ollama, LM Studio, or Custom URL) in the UI without editing YAML or restarting `roam up`, backed by `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` with thread-safe live catalog reload.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## Site style, MVP copy, and thinking presence

- The live MVP plan is kept at `docs/plan/plan-live-mvp.md`.
- The phone app in `web/` takes its colors, type, and chrome from `site/`. Ground is white and black, ink, quiet gray, and a hairline rule. No slate, sky, emerald, red wash, mint, brass, cream, clay, or neon.
- Wide windows use the site's top bar. Narrow windows keep one bottom nav with a safe area. The current page is an underline and weight. The 3D hero stays on the site.
- The site keeps its look. Its copy changes to the live MVP: ACP text, tool prompts, and diffs; a real terminal for CLI agents; voice on this connection; scan or connect a local model. `supports_audio` means the model accepts an audio turn.
- Agent output stays on the existing websocket frames. Consecutive assistant chunks grow in one turn. While a session is `running` and text is not arriving, the stream shows the word Thinking on a native progress element. No new event type, no looping spinner.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## Phone session page, stop, delete, and the response mark

- The site-style plan is kept at `docs/plan/plan-phone-chrome.md`.
- There is no delete control and no `DELETE /api/v1/sessions/{id}`. The error on the phone is Stop: `postSessionStop` fails when `LatestCheckpoint` is missing, and the Stop button renders for every status.
- Stop returns 200 with `paused_resumable` even when the checkpoint id is empty. A process that cannot be paused returns one short sentence. The button is shown only while the status is `running` or `waiting_permission`.
- Delete stops a live session, removes the session row and a roam-managed worktree, and does not delete the project folder. One confirmation.
- Diff is shown only when `project.vcs_type` is `git`. A GitHub remote is not required. A failed diff says `Could not read the project diff.` and does not print the raw git error.
- Opening a session fills the page. The session list and the new-session form open from a left modal dialog. The shell nav stays.
- The response mark is hidden until the user sends, and it is shown only while that turn is in flight. Reduced motion keeps a static word. Header status words stay.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## Lean scope and unused code removal (MCP-first, voice-first)

- The auto-discovery plan is kept at `docs/plan/plan-auto-discovery.md`.
- Roam's core vision is a voice-first, Tailscale-locked phone-to-laptop bridge. External services (GitHub, GitLab, Slack, Telegram, Jira, etc.) are handled by the agents and models via MCP — not custom Roam integrations.
- Voice runs directly over the local connection using the same chosen and connected model/agent (native audio pass-through when supported, or free on-device dictation / optional local offline Whisper for text-only CLIs) — never requiring any paid third-party speech-to-text or voice service.
- Remove `internal/forge/`, `internal/mcp/forge_tools.go`, `github.com/drone/go-scm` from `go.mod`, forge CLI probing (`gh`, `glab`, `tea`) from `internal/discovery/`, forge capability/project fields from `internal/server/` and `web/src/`, and stale "any forge" copy from `site/`.
- Keep `internal/vcs/` (local `git` diff and optional worktree isolation) and keep existing SQLite `0001_init.sql` columns untouched so existing `roam.db` files remain backward-compatible without a destructive migration.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## Quiet session screen

- The phone-session plan is kept at `docs/plan/plan-session-page.md`.
- An open session is the conversation. The composer is the main control: a full-width row pinned to the bottom safe area, with no resting border. The message field takes the width. Voice is a small microphone icon, the way WhatsApp and Telegram mark it, with the accessible name Press to speak. The transcript has no frame.
- One menu button sits at the top left. Its accessible name is Menu. It opens the existing sessions dialog.
- The conversation does not show the shell tabs, Connect / Scan, the agent and model line, Diff, Stop, Resume, or Switch Model. Those stay in the menu, with the session list.
- Projects and Device move into that menu. The tab bar goes away, so the app has one navigation.
- With no session open, the page is the menu button and one sentence. The list and the new-session form stay in the menu.
- Permission prompts stay in the transcript. Voice stays in the composer. Delete still asks first.
- No sparkle, suggestion chips, avatar, gradient, pill, or new palette. The site tokens stay.
- Keyboard focus keeps a visible ring. The composer is not auto-focused. The dialog contains its scroll.
- No API change. Do not merge to `main`. Land on `merge/progress-till-now`.
- The review checklist is the vendored Vercel guidelines at `.agents/skills/web-design-guidelines/`. The snapshot hash matches `d246b026f4f29b5823a9cc857f9edf3d2507002e055e32040cadeaf3b38e0234`.

## Full-page menu and a visible composer

- The quiet-screen plan is kept at `docs/plan/plan-quiet-screen.md`.
- The sessions menu fills the viewport on every width. Close and Escape dismiss it. A tap on the menu surface does not.
- The first Sessions page opens the newest session from `GET /api/v1/sessions` (`updated_at` descending) and that session's project. An empty list is the page: the session list and a New session button. Choosing Sessions shows that list and does not reopen the newest session by itself.
- The message field uses the existing surface and a hairline so it separates from the page. The microphone stays a small icon named Press to speak. Send stays ink. The transcript stays unframed.
- The system keyboard stays down until the person taps the field. When it is open, the field stays above it. There is no custom keyboard.
- No API change. Do not merge to `main`. Land on `merge/progress-till-now`.

## A stored session keeps working

- The full-page menu plan is kept at `docs/plan/plan-full-page-menu.md`.
- The phone lists sessions from `roam.db`. Resume and send only work for a session the running process still holds. After `roam up` exits, that hold is gone and the row remains.
- Resume of a stored row must continue that same roam session. It must not panic. Send must deliver the message once. Switch Model must use the same attach. A permission whose process is gone expires instead of saying the session is missing.
- A deleted row stays not found. A missing agent or a missing folder is a named error with a next action. Do not start every stored agent at boot.
- A terminal ended by the agent is continuable. Continue does not branch on agent id. The ACP adapter reopens the stored native session with `session/resume` when advertised, otherwise `session/load` when `loadSession` is true. Replayed load updates are not stored again. A PTY, or an agent that advertises neither, starts once with the stored checkpoint brief. A native session that is gone starts once the same way. A failure to spawn the agent is returned. No resume flag per binary.
- No schema change. No phone layout change. Do not merge to `main`. Land on `merge/progress-till-now`.

## Rich streaming Markdown and refined dark UI

- The stored-session resume plan is kept at `docs/plan/plan-stored-session-resume.md`.
- Do not use A2UI for rendering agent chat output: external CLI agents stream standard Markdown, not A2UI JSON.
- Use `marked` (`marked.lexer` only, ~12 KB gzipped) mapped to pure React elements (no `dangerouslySetInnerHTML`, raw HTML escaped as literal text, link protocol allowlist `http:`/`https:`/`mailto:`) with block-level `React.memo` so streaming updates only re-render the trailing open block.
- Use `highlight.js/lib/core` with dynamic `import()` for ~12 common languages; render plain monospace while a code fence is streaming and highlight asynchronously once settled.
- Replace pure `#000000` dark ground and `#8a8a8a` harsh borders in `web/src/theme/tokens.css` with a calm 3-step charcoal elevation hierarchy (`#111113` canvas, `#18181b` surface, `#202024` subtle surface, `#141417` code well, `#2c2c32` soft hairline) and restrained WCAG-AA semantic link/danger/success/diff tokens, keeping full light-mode parity.
- No Go daemon, SQLite schema, REST API, or WebSocket changes. Do not merge to `main`. Land on `merge/progress-till-now`.

## ACP Markdown rendering, turn ordering, working presence, and refined accent tokens

- The markdown-dark-ui plan is kept at `docs/plan/plan-markdown-dark-ui.md`.
- Persist and broadcast `event.input` after session validation/attachment and immediately before `provider.SendInput` runs, so user messages always have a lower SQLite ID and arrive on `/ws` before agent reply chunks (fixes agent message appearing above user message).
- Extend `wsClient.ts` `ChunkStream` to preserve ACP `"agent"` and `"thought"` streams so both existing stored SQLite sessions and new ACP sessions render Markdown cleanly via `MarkdownContent` without DB migration, while keeping raw `"thought"` chunks out of the prose transcript.
- Render coding-agent `file://` and relative-path Markdown links as clean inert monospace file chips (never `<a href="file://...">`), keeping `javascript:`/`data:` blocked as plain text.
- Wire immediate `pendingSend` state from `VoiceInputBar`/`SessionsPanel` into `SessionStream` alongside `stream: "thought"` and active turn detection so users see an unmistakable, calm `Working…` / `Thinking…` indicator from the moment they submit until the turn settles or errors.
- Add clean, approachable terminal-inspired semantic accent tokens (`--color-accent-code`, `--color-status-working`, `--color-status-thinking`) solely in `web/src/theme/tokens.css` with WCAG-AA light/dark parity and zero hardcoded hex literals in components.
- Always rebuild the embedded PWA via `make build-pwa` (not bare `make build`). Do not merge to `main`. Land on `merge/progress-till-now`.

## Welcome menu

- The ACP Markdown plan stays at `docs/plan/plan.md`. This drill is `docs/plan/menu-welcome/`. Issue ids start at issue-128.
- The menu is a full-page dialog. It opens on the heading Welcome, then the loaded session rows, then a pinned bottom group: Create or update session, Create project, and Device.
- There is no Settings page, so the menu has no Settings key. Device stays, because it is the paired-phone page and the menu is the only way to open it.
- Create and update leave the menu. Create or update session closes the menu and opens one dialog with the existing new-session form. A paused session also shows Switch Model there. Connect / Scan lives in that dialog.
- Create project closes the menu and opens the existing Projects page, where the new-project form already is.
- Diff and Stop sit on the open conversation. The session list has no project switcher. Each row can show its project name.
- Live model text already arrives per token. OpenAI SSE emits each delta, ACP emits each `session/update` chunk, the engine publishes those chunks on the websocket, and `SessionStream` paints them while the turn is running. This drill adds no streaming code.
- No API or schema change. Do not merge to `main`. Land on `merge/progress-till-now`.

## Standalone headless roam-runner CLI

- The prior ACP Markdown plan is archived at `docs/plan/plan-acp-markdown.md`.
- Keep discovery and agent execution inside `roam` (no second Go repo) and expose a second lightweight standalone binary `cmd/roam-runner` backed by `internal/runner` (zero transitive dependency on `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui`).
- External cross-language callers (such as Python `batch-apply`) invoke `roam-runner discover --json` and `roam-runner run --json|--stream` as a subprocess with strict JSON/NDJSON on stdout, logs on stderr only, default `--permission-mode deny`, and exit codes `0` (ok), `1` (runtime/agent error), `2` (invalid args/unknown agent), `124` (timeout).
- Publish standalone `roam-runner` archives via `.goreleaser.yaml` and `make build-runner` without changing `cmd/roam`. Do not merge to `main`; land on `merge/progress-till-now`.

## Green suite and GoReleaser check

- The roam-runner plan is archived at `docs/plan/plan-roam-runner.md`.
- If a test fails only because it requires behavior that was already removed, delete that test. Do not edit a passing test to chase the new behavior.
- `roam up --lan` prints `/pair/<token>`. `test/e2e` still waits for `/pair?code=`, so those three Go tests are deleted. `?code=` pairing stays. The handoff, replay, and security journeys are not rewritten here.
- `goreleaser check` with v2.20.6 validates `.goreleaser.yaml` when the checkout has a git remote, and exits 1 on this checkout because no remote is configured. Make and CI run that check. Do not merge to `main`.

## Remove unused VCS MCP tools and Git write methods

- The prior green-suite plan is archived at `docs/plan/plan-green-suite.md`.
- Codebase scan: production Roam (`cmd/roam`, `internal/server`, `internal/session`) only uses local read-only Git (`DiffStat`, `DiffFile`, `HeadSHA`, `CaptureSnapshot`) plus `WorktreeManager` and `WriterLease`. `internal/mcp/vcs_tools.go` (`RegisterVCSTools`) and `internal/vcs` methods `Commit`, `Push`, `Revert`, `ReadBlob`, and `Status` are unused in production and only referenced by tests.
- Remove Roam's unused `vcs.*` MCP tools (`internal/mcp/vcs_tools.go`, `internal/mcp/vcs_forge_tools.go`, `internal/mcp/vcs_forge_tools_test.go`, and update `internal/mcp/no_forge_test.go`) and remove unused Git write/read methods (`Commit`, `Push`, `Revert`, `ReadBlob`, `Status` and their dead helpers/types) from `internal/vcs`, keeping `internal/vcs` strictly a local read-only diff/snapshot and worktree layer while agents handle git writes via their own shell/MCP tools.
- Include an independent sibling issue to isolate non-discovery `cmd/roam` `roam up` tests (`up_test.go`, `up_lan_test.go`, `up_lan_cookie_test.go`, `startup_ux_test.go`, `pair_e2e_test.go`, `session_start_e2e_test.go`) from host `PATH` agents and localhost Ollama/LM Studio probes so `go test -race ./...` passes reliably both in clean CI and on developer machines with `agy`/`grok` installed, without altering `serveUp`'s synchronous 6s discovery contract or `real_up_discovery_test.go`.
- Do not merge to `main`/`master`. Land on `merge/progress-till-now`.
