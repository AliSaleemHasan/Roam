# Roam: implementation plan

## 1. Executive summary and problem statement

Developers who run local AI coding agents (`claude`, `codex`, `gemini`, `agy`, `grok`, `t3code`, `ollama`) must return to their desk whenever an agent asks for permission, hits a token limit, or needs another prompt. Current remote tools are locked to one subscription, render cramped 80-column terminals, require Postgres/Docker stacks, or drop progress on rate limits. Roam ships a single zero-CGO Go binary with an embedded React/TypeScript/Vite/Tailwind PWA and a separate static docs site (`site/`). It links any local agent or LLM to any local VCS or Git forge over owner-only Tailscale (`tsnet`), with no hardcoded workflow rules and checkpointed cross-model resume.

Non-goals for v0.1:
- Mobile IDE or full project file-tree viewer.
- Hardcoded workflow rules, forced modes, or static diff-risk heuristics.
- Cloud relay servers or multi-tenant SaaS hosting.
- External databases (Postgres), Redis, Docker, or local Node/Python runtimes.
- Native mobile apps (Expo), Telegram bots, or `whisper.cpp` auto-install (all deferred to v0.2).

## 2. MVP scope vs later

| Capability | MVP (v0.1) | Later (v0.2+) | Reason |
|---|---|---|---|
| Runtime and storage | Single Go binary (`roam up`), pure-Go SQLite WAL behind `Store` | Postgres + River `Store` | One-command setup now; swap storage later without rewriting core logic |
| Networking and auth | Embedded `tsnet` WireGuard + auto-TLS (Funnel off), `WhoIs` owner lock, 5-min QR cookie, REST/WS `Origin` guard, dev-only `--lan` | Biometric gates in native app | Private remote access on day 1 at $0 infra cost |
| Agent adapters | ACP (`coder/acp-go-sdk`), OpenAI-compat HTTP (bounded Go tool loop), CLI/PTY (`creack/pty` + `agents.yaml`) | Community adapter catalog | Structured control for ACP/HTTP plus 5-line YAML support for any CLI |
| Local tools | Built-in local MCP/Tool server (`VCS`, `Forge`, `Skill`, `UI Block`), first-run auto-scanner | External MCP plugin UI | Open-ended control without static workflows |
| VCS and forges | Local `git` + default `git worktree` (or single-writer lease), `drone/go-scm` + `gh`/`glab`/`tea` | `jj` and `hg` drivers | Covers major forges immediately without touching desktop editor files |
| Fault tolerance | SQLite WAL checkpoints (tracked + untracked snapshots), native `/resume`, cross-model `/handoff` | Automatic fallback chains | Resumes work after token limits or crashes |
| Voice | Same-model native audio + phone Web Speech API / OS dictation | `roam voice setup` (`whisper.cpp` auto-download) | Zero extra download or third-party STT key on day 1 |
| Clients | Embedded React/TS/Vite/Tailwind PWA (`//go:embed`) + static `site/` | Expo mobile app + Telegram long-polling alerts | Zero app-store friction and rich mobile diff cards immediately |

## 3. System architecture

Roam runs as one local Go process on the developer's machine. `//go:embed` packs the pre-compressed React/TS/Vite/Tailwind PWA inside the binary and serves it only over embedded Tailscale (`tsnet`, Funnel disabled). First-run `roam up` scans installed CLIs, local LLM servers, `gh`/`glab`, and local repos, locks `owner_login` in SQLite, and prints a 5-minute QR code. Inside the binary, `chi` + `coder/websocket` routes commands to a concurrent `SessionEngine`. Sessions call `AgentProvider` adapters, share a built-in local MCP/Tool server, isolate edits in `git worktree` checkouts, and write events/checkpoints to SQLite WAL. `site/` is a separate static site with zero link to any daemon.

```mermaid
flowchart LR
  subgraph Client["Phone Browser"]
    PWA["Embedded PWA (React + TS + Vite + Tailwind)"]
    Voice["Voice (Native Audio / Web Speech)"]
    Voice --> PWA
  end

  subgraph Edge["Zero-Trust Gateway"]
    TSNet["tsnet WireGuard + TLS (:443, Funnel OFF)"]
    Auth["WhoIs Owner Lock + QR Cookie + Origin Guard"]
    TSNet --> Auth
  end

  subgraph Daemon["Local Go Daemon (Single Binary)"]
    API["HTTP/WS Server (chi + coder/websocket)"]
    Session["Session Engine (Checkpoints + Handoff)"]
    MCP["Local MCP / Tool Server + Auto-Discovery"]
    VCS["Git Worktree Pool + Untracked Diffs"]
    Store[("SQLite WAL (modernc.org/sqlite)")]
    API --> Session
    Session --> MCP
    Session --> VCS
    Session --> Store
    API --> Store
    MCP --> VCS
  end

  subgraph Adapters["Adapters"]
    ACP["ACP (coder/acp-go-sdk)"]
    OAI["OpenAI-Compat HTTP (Tool Loop)"]
    PTY["CLI / PTY (creack/pty + agents.yaml)"]
    Repos["Local Repos (workspace_roots)"]
    Forge["Forges (drone/go-scm + gh/glab/tea)"]
  end

  Site["Static Docs Site (site/)"]

  PWA -- "HTTPS / WSS" --> TSNet
  Auth --> API
  Session --> ACP
  Session --> OAI
  Session --> PTY
  VCS --> Repos
  MCP --> Forge
```

Trust boundaries:
1. Phone to `tsnet`: only the owner's Tailnet reaches `:443`; `lc.WhoIs()` rejects shared, tagged, or other-user nodes (`403`).
2. Paired device to API: all routes after `/pair` need a valid `HttpOnly; Secure; SameSite=Strict` cookie and matching `Origin` on mutating REST and WS calls. Remote clients cannot edit local YAML files.
3. Daemon to host: project creation and diff reads resolve symlinks inside `workspace_roots`. API keys live in OS keychain or env vars, never in SQLite or browser responses, and logs redact secret patterns.
4. `site/`: static files only, isolated from local daemons.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Backend and WS | Go + `chi` + `coder/websocket` | Node.js, Rust, Gin | One static binary, native goroutines per session, minimal dependencies |
| Storage | `modernc.org/sqlite` (WAL, zero CGO) behind `Store` | Postgres + River, `go-sqlite3` | Cross-compiles cleanly with zero DB install; `Store` seam keeps Postgres open for v2 |
| Networking | Embedded `tsnet` + dev-only `--lan` | Cloud relay, Cloudflare Tunnel, SSH/tmux | Private WireGuard mesh with auto-TLS for `wss://` and mic, zero open ports |
| Agent adapters | ACP + OpenAI-compat tool loop + `creack/pty` YAML | Per-vendor SDKs, raw tmux | Structured tools/resume where supported; 5-line YAML for any other CLI |
| VCS and forges | `git` CLI (`worktree`) + `drone/go-scm` + `gh`/`glab`/`tea` | Official per-forge SDKs only, `go-git` | Reuses local SSH keys and logged-in forge CLIs with multi-forge fallback |
| Caching | In-memory ring buffer + LRU + `singleflight` | Redis | Sub-millisecond local reads without a second daemon |
| Embedded PWA | React + TS + Vite + Tailwind (`//go:embed`) | Svelte, HTMX, React Native only | Fast zero-install PWA and shares React/TS with a v0.2 Expo app |
| Public docs | Static `site/` on GitHub/Cloudflare Pages | Hosted web app | Free, fast, zero runtime coupling |

## 5. Data models

The single host owner owns all records in `~/.roam/roam.db`. Only the Go daemon writes to SQLite.

Entities: `daemon_meta` (`owner_login`, `schema_version`), `projects` (`id`, `name`, `path` unique realpath, `vcs_type`, `forge_type`, `forge_remote`), `sessions` (`id`, `project_id`, `agent_id`, `model_id`, `worktree_path`, `branch`, `status`, `native_session_id`, `last_event_id`), `events` (`id` autoincrement, `session_id`, `seq`, `kind`, `payload_json`), `checkpoints` (`id`, `session_id`, `step_index`, `native_session_id`, `summary_brief`, `git_head_sha`, `diff_patch`, `untracked_manifest_json`, `failure_reason`), `permission_prompts` (`id`, `session_id`, `tool_name`, `payload_json`, `status`, `decided_at`), `devices` (`id`, `name`, `tailscale_user`, `cookie_hash` unique, `expires_at`, `revoked_at`), `pairing_tokens` (`token_hash` PK, `expires_at`, `used_at`), `idempotency_keys` (`key` PK, `device_id`, `route`, `status_code`, `response_json`, `expires_at`), `audit_log` (`id`, `device_id`, `session_id`, `action`, `metadata_json`).

```mermaid
erDiagram
  PROJECTS ||--o{ SESSIONS : owns
  SESSIONS ||--o{ EVENTS : emits
  SESSIONS ||--o{ CHECKPOINTS : saves
  SESSIONS ||--o{ PERMISSION_PROMPTS : requests
  DEVICES ||--o{ AUDIT_LOG : triggers
  DEVICES ||--o{ IDEMPOTENCY_KEYS : scopes

  PROJECTS {
    text id PK
    text name
    text path UK
    text vcs_type
    text forge_type
    text forge_remote
    int updated_at
  }

  SESSIONS {
    text id PK
    text project_id FK
    text agent_id
    text model_id
    text worktree_path
    text branch
    text status
    text native_session_id
    int last_event_id
    int updated_at
  }

  EVENTS {
    int id PK
    text session_id FK
    int seq
    text kind
    text payload_json
    int created_at
  }

  CHECKPOINTS {
    text id PK
    text session_id FK
    int step_index
    text native_session_id
    text summary_brief
    text git_head_sha
    text diff_patch
    text untracked_manifest_json
    text failure_reason
    int created_at
  }

  PERMISSION_PROMPTS {
    text id PK
    text session_id FK
    text tool_name
    text payload_json
    text status
    int decided_at
  }

  DEVICES {
    text id PK
    text name
    text tailscale_user
    text cookie_hash UK
    int expires_at
    int revoked_at
  }

  PAIRING_TOKENS {
    text token_hash PK
    int expires_at
    int used_at
  }

  IDEMPOTENCY_KEYS {
    text key PK
    text device_id FK
    text route
    int status_code
    text response_json
    int expires_at
  }

  AUDIT_LOG {
    int id PK
    text device_id FK
    text session_id
    text action
    text metadata_json
    int created_at
  }
```

Pragmas, indexes, caching, and migrations:
- Pragmas: `journal_mode=WAL`, `synchronous=NORMAL`, `busy_timeout=5000`, `foreign_keys=ON`, `cache_size=-32000`.
- Indexes: `UX_events_session_id (session_id, id)`, `IDX_sessions_proj_updated (project_id, updated_at DESC, id DESC)`, `IDX_checkpoints_session (session_id, created_at DESC)`, `IDX_perm_session_status (session_id, status)`, `IDX_audit_created (created_at DESC)`, `IDX_idem_expires (expires_at)`.
- Pagination: keyset cursors on `/projects`, `/sessions` (`cursor=<updated_at>:<id>&limit=25`), and `/events` (`after=<event_id>&limit=200`).
- Caching: 500-event RAM ring buffer per session, 15s LRU + `singleflight` cache for git/forge reads (cleared on write), `fsnotify`-refreshed discovery cache, pre-compressed `immutable` Vite assets + `ETag` on `index.html`, and client optimistic state reconciled by `last_event_id`.
- Caps and migrations: 256 KB max event payload, 2 MB max checkpoint diff, last 50 checkpoints per session, hourly pruning of expired tokens/keys, and transactional embedded SQL migrations after backing up `roam.db` to `roam.db.bak.<version>`.

## 6. API and event contracts

HTTP errors return RFC 9457 `application/problem+json` (`type`, `title`, `status`, `detail`, `code`, `request_id`). All API routes enforce `WhoIs`; all routes after `/pair` require the device cookie; all mutating routes and `/ws` enforce matching `Origin`. Mutating `POST` routes accept `Idempotency-Key` (24h TTL per device/route).

| Operation | Auth | Idempotency | Request | Response |
|---|---|---|---|---|
| `POST /api/v1/pair` | `WhoIs` (5 req/min) | Single-use burn | `{ code, device_name }` | `200` + `Set-Cookie` (30d); `{ device_id, tailscale_user }` |
| `GET /api/v1/me` | `WhoIs` + Cookie | Safe | — | `200 { device_id, tailscale_user, paired_at }` |
| `GET /api/v1/capabilities` | `WhoIs` + Cookie | Safe | — | `200 { agents[], providers[], skills[], forges[] }` |
| `GET /api/v1/projects` | `WhoIs` + Cookie | Safe | `cursor`, `limit` | `200 { items[], next_cursor }` |
| `POST /api/v1/projects` | `WhoIs` + Cookie + `Origin` | `Idempotency-Key` | `{ name, root_id, init_git }` | `201 { project }` |
| `GET /api/v1/projects/:id/diff` | `WhoIs` + Cookie | Safe | `session_id?`, `stat=1` or `file=<path>` | `200 { files[] }` or `{ path, hunk, truncated }` |
| `GET /api/v1/sessions` | `WhoIs` + Cookie | Safe | `project_id?`, `status?`, `cursor`, `limit` | `200 { items[], next_cursor }` |
| `POST /api/v1/sessions` | `WhoIs` + Cookie + `Origin` | `Idempotency-Key` | `{ project_id, agent_id, model_id, use_worktree, initial_prompt? }` | `201 { session }` |
| `GET /api/v1/sessions/:id` | `WhoIs` + Cookie | Safe | — | `200 { session, latest_checkpoint, pending_permissions[] }` |
| `POST /api/v1/sessions/:id/input` | `WhoIs` + Cookie + `Origin` | `Idempotency-Key` | `{ text }` or `multipart` audio (<= 15 MB) | `202 { accepted_event_id }` |
| `POST /api/v1/sessions/:id/resume` | `WhoIs` + Cookie + `Origin` | `Idempotency-Key` | `{ override_prompt? }` | `202 { session, resumed_from_checkpoint_id }` |
| `POST /api/v1/sessions/:id/handoff` | `WhoIs` + Cookie + `Origin` | `Idempotency-Key` | `{ target_agent_id, target_model_id, note? }` | `202 { session, handoff_checkpoint_id }` |
| `POST /api/v1/sessions/:id/permission/:perm_id` | `WhoIs` + Cookie + `Origin` | By `perm_id` | `{ decision: allow \| deny }` | `200 { permission_id, status }` |
| `POST /api/v1/sessions/:id/stop` | `WhoIs` + Cookie + `Origin` | Idempotent | — | `200 { session_id, status, checkpoint_id }` |

WebSocket (`GET /ws?session_id=<id>&after=<last_event_id>`, `WhoIs` + Cookie + `Origin`):
- Server frames: `event.chunk` (`stdout|assistant`), `event.block` (`markdown|code_blob|diff_hunk|terminal`), `event.permission`, `event.checkpoint`, `event.status` (`running|waiting_permission|paused_resumable|completed|failed`), `resync.required`.
- Client frames: `ping`, `permission.reply` (`permission_id`, `decision`).

## 7. Errors and resilience

- Failure classification: map adapter errors to `TOKEN_LIMIT`, `RATE_LIMITED_429`, `AUTH_ERROR`, `NETWORK_ERROR`, `PROCESS_CRASH`, or `USER_STOPPED`. On recoverable errors or `/stop`, save step index, native session ID, tracked `git diff`, and untracked-file manifest to `checkpoints`, then set status `paused_resumable`.
- Cross-model handoff: `/handoff` builds a bounded brief (goal, completed steps, failure reason, HEAD SHA, changed/untracked files, diff excerpt) and starts the target model in the same worktree.
- Timeouts and loops: LLM HTTP uses 15s connect, 90s idle stream, max 2 jittered retries on transient `5xx`/network errors, and zero retries on `401`/`403`/quota errors. OpenAI-compat tool loops cap at 25 turns per prompt and 5 min per tool call. Git/Forge calls time out at 15s (60s for push/fetch).
- Backpressure and batching: each WS client has a 256-frame non-blocking queue; slow clients drop intermediate `event.chunk` frames and get `resync.required` to replay via `after=<last_event_id>`. Stdout chunks flush to SQLite every 50ms; blocks, permissions, checkpoints, and status flush immediately.
- Writer safety and poison frames: sessions default to `use_worktree: true`; opting out acquires a per-path mutex (`409 Conflict` if busy). Three consecutive malformed ACP or tool-call JSON frames pause the session with `PROTOCOL_ERROR`.

## 8. Testing

- Unit seams (`go test ./...`, <2s): `:memory:` SQLite migrations/replay/burn/idempotency/pruning (`internal/store`); real `git` in `t.TempDir()` for worktrees, writer lease, and tracked + untracked snapshots (`internal/vcs`); YAML schema, symlink escape, and redaction (`internal/config`); `httptest` contracts for `WhoIs` `403`, burned QR `401`, REST/WS `Origin` `403`, RFC 9457, and idempotency (`internal/server`).
- Contract binary (`testdata/fake-agent`): deterministic Go binary implementing ACP and PTY modes with flags for streaming, permission prompts, `TOKEN_LIMIT`, and `SIGKILL` crashes, paired with `httptest` OpenAI-compat and `drone/go-scm` fixtures.
- Frontend (`web/`): Vitest tests for `last_event_id` reconnect state and rich block rendering.
- Journey tests: loopback `--lan` E2E (`pair` -> `fake-agent` -> approve permission -> `TOKEN_LIMIT` -> `/handoff` to mock OpenAI model -> WS disconnect replay) plus optional local Docker Compose Forgejo smoke test.
- Untested in v0.1 CI: live Tailscale control plane, paid cloud LLM billing, and real phone microphone hardware (checked manually before release).

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Init Go module, monorepo layout, CLI skeleton, and redacting logger | — | `go.mod`, `cmd/roam/`, `internal/`, secret-redacting `slog`, Makefile |
| task-002 | Implement SQLite WAL Store, migrations, and retention pruning | task-001 | `modernc.org/sqlite`, `Store` interface, 10 tables, WAL pragmas, `.bak` backup, pruning |
| task-003 | Build local YAML config loader, keychain vault, and path boundary | task-001 | `agents.yaml`/`providers.yaml` schema, keychain/env lookup, symlink-resolved `workspace_roots` |
| task-004 | Implement Git VCS driver, worktree pool, writer lease, and diff snapshots | task-001 | `VCS` interface, worktrees/GC, single-writer lease, tracked + untracked snapshots |
| task-005 | Implement Forge interface with drone/go-scm and gh/glab/tea drivers | task-001 | 6-method `Forge` interface, `drone/go-scm`, `gh`/`glab`/`tea` CLI drivers, fixtures |
| task-006 | Build first-run auto-discovery scanner and local skill registry | task-003 | Scans `$PATH` agents, Ollama/LM Studio, `gh`/`glab`, repos, `.agents/skills` + `fsnotify` |
| task-007 | Implement tsnet TLS, WhoIs owner lock, QR pairing, and CSRF/Origin auth | task-002, task-003 | `tsnet` `:443` (Funnel off), `owner_login` lock, 5-min QR token, cookie, REST/WS `Origin`, `--lan` |
| task-008 | Build local MCP/Tool server exposing VCS, Forge, Skill, and UI blocks | task-004, task-005, task-006 | Local MCP/Tool registry for `vcs.*`, `forge.*`, `skill.*`, `ui.show_*` with timeouts |
| task-009 | Implement AgentProvider interface, ACP adapter, and CLI/PTY YAML adapter | task-003, task-008 | `AgentProvider`, `coder/acp-go-sdk`, `creack/pty` YAML wrapper + prompt relay |
| task-010 | Implement OpenAI-compat HTTP adapter with bounded tool loop and audio | task-003, task-008 | SSE parser, 25-turn tool loop, 429/token-limit classifier, native audio pass-through |
| task-011 | Build multi-project Session Engine with checkpoints and cross-model handoff | task-002, task-004, task-009, task-010 | Goroutine pool, 50ms batched flush, failure classifier, `/resume` & `/handoff` brief |
| task-012 | Build REST API, idempotency, LRU/singleflight cache, and WS replay hub | task-006, task-007, task-011 | `/api/v1/*`, RFC 9457, `Idempotency-Key`, 15s LRU+`singleflight`, 500-event ring buffer |
| task-013 | Scaffold React/TS/Vite/Tailwind PWA with pairing and WS reconnect client | task-012 | `web/` setup, QR pairing, multi-project threads, `last_event_id` WS client, Vitest |
| task-014 | Build PWA dynamic block renderer, virtualized stream, voice, and handoff UI | task-013 | Rich blocks, virtualized stream, Allow/Deny, voice bar, Resume/Handoff modal |
| task-015 | Embed pre-compressed PWA via //go:embed and wire roam CLI commands | task-012, task-014 | Brotli/Gzip `//go:embed`, `roam up`, `roam devices`, `roam provider/agent add`, QR printer |
| task-016 | Build static public landing website and provider YAML docs in site/ | task-001 | Air-gapped landing page, install guide, security overview, YAML docs |
| task-017 | Add fake-agent E2E tests for handoff recovery, WS replay, and auth security | task-015 | `testdata/fake-agent`, handoff journey, WS replay, `WhoIs`/CSRF/rate-limit tests |
| task-018 | Configure cross-platform single-binary release pipeline and CI | task-016, task-017 | GitHub Actions (`go test -race`, Vitest), `CGO_ENABLED=0` release binaries, `site/` Pages |

## 10. Security and compliance

- In-scope threats: unauthorized network/Tailnet access, QR replay or `/pair` brute force, CSRF/CSWSH, secret leaks in logs/SQLite/UI, path traversal outside `workspace_roots`, and remote tampering with local YAML configs.
- Controls: `tsnet` only (Funnel off, no `0.0.0.0`); `owner_login` locked in `daemon_meta` on first run; `lc.WhoIs()` on every request (`403` for shared/tagged/other users); 32-byte `crypto/rand` 5-min SHA-256 QR token (5 req/min, single-use burn); `HttpOnly; Secure; SameSite=Strict` cookie (30d TTL, SHA-256 hashed, `roam devices revoke <id>`); strict `Origin` check on mutating REST and WS; read-only remote config; OS keychain/env secrets + redaction filter (`sk-`, `ghp_`, `glpat-`); `filepath.EvalSymlinks` containment in `workspace_roots`; `--lan` opt-in dev warning; local `audit_log` with zero external telemetry.
- Out-of-scope threats (v0.1): compromised host OS/root, compromised Tailscale account, or malicious commands configured/approved by the owner locally.

## 11. Rollout and operations

- Environments: local dev (`roam up --lan --dev-web-proxy http://localhost:5173`), personal release (`CGO_ENABLED=0` single binary for Linux/macOS/Windows with embedded `web/dist`), and static `site/` on GitHub/Cloudflare Pages.
- First deploy: download `roam`, run `roam up` (authenticates `tsnet`, scans agents/LLMs/repos, prints QR), open Tailscale on phone, scan QR, install PWA to Home Screen.
- Flags and ops: `--no-pair`, `--lan`, `--worktree=false`; transactional SQLite migrations with `roam.db.bak.<version>`; redacted JSON logs (`~/.roam/roam.log`); loopback `/healthz`; `roam status` / `roam devices list`.
- Rollback: stop `roam`, restore the previous binary, copy `roam.db.bak.<version>` back to `roam.db` if a migration ran, and restart.
