# Architecture Notes — Roam (`roam`)

Source reviewed: `architecture.canvas` (plus `mvp.md`, `languages_and_frameworks.md`, `connection_note_phast_one.md`, `context.md`).

## What the canvas decides

- **Product identity:** Local-first, zero-defined-rules bridge linking any local coding agent or LLM with any local VCS/remote Git forge and a developer's phone—not a mobile file-tree IDE and not a hardcoded workflow tool.
- **Runtime stack & packaging:**
  - Single zero-CGO Go binary daemon (`chi` + `coder/websocket` + pure-Go `modernc.org/sqlite` in WAL mode + embedded `tsnet`).
  - Embedded mobile-first PWA (`web/`, React + TypeScript + Vite + Tailwind) compiled and pre-compressed into the Go binary via `//go:embed`.
  - Separate static public website & docs (`site/`, GitHub/Cloudflare Pages) with zero runtime link to the user's daemon.
- **Zero-trust security boundary:** Embedded `tsnet` WireGuard + auto Let's Encrypt TLS (Funnel hard-disabled, never binds `0.0.0.0`), `lc.WhoIs()` owner-only verification on every HTTP/WS request, 5-minute 1-time 32-byte QR pairing token (SHA-256 hashed) issuing an `HttpOnly; Secure; SameSite=Strict` cookie, WS `Origin` check, local-only YAML config, OS keychain/env secret isolation, and secret-redacted logs.
- **Universal extensibility (3 agent protocols + pluggable VCS/Forge):**
  - `AgentProvider`: ACP (`coder/acp-go-sdk`), CLI/PTY (`creack/pty` + local `agents.yaml`), and OpenAI-compatible HTTP (`providers.yaml`).
  - `VCS`: `git` CLI + worktrees (extensible to `jj`/`hg`).
  - `Forge`: thin interface over `drone/go-scm` + optional zero-token local CLI drivers (`gh`, `glab`, `tea`).
  - Built-in local MCP / Tool server exposing `VCS`, `Forge`, `Skill`, and `UI Block` capabilities dynamically to connected models/agents.
- **Fault tolerance & realtime streaming:**
  - Incremental SQLite WAL event/checkpoint ledger (`projects`, `sessions`, `events`, `checkpoints`, `permission_prompts`, `devices`, `pairing_tokens`, `audit_log`).
  - Native session resume and cross-model handoff (`POST /api/v1/sessions/:id/handoff`) compiling goal + steps + current git diff on token limit, 429, or crash.
  - Per-session in-memory ring buffer (~500 events), ~50ms batched SQLite flushes, backpressure-safe WS streaming with `after=<last_event_id>` replay, and LRU + `singleflight` short-TTL cache for git/forge reads.
- **Zero-config voice:** v0.1 uses same-model native audio pass-through (when supported) + phone Web Speech API / OS dictation fallback; v0.2 adds 1-command auto-downloaded `whisper.cpp` (`roam voice setup`).

## What is weak

1. **Asymmetry across the 3 `AgentProvider` adapters & MCP injection:**
   - The canvas wires the built-in MCP / Tool Server uniformly into ACP, PTY, and OpenAI-compat, but the three protocols behave very differently:
     - **ACP** natively supports `mcpServers`, structured tool/permission callbacks, and session IDs.
     - **OpenAI-Compat HTTP** is stateless completions—to call local VCS/Forge/UI-block tools, `roam` itself must run a bounded tool-calling agent loop (max turns, timeouts, tool execution).
     - **CLI / PTY** wraps opaque terminal programs (`agy`, `grok`, `t3code`, `aider`); you cannot reliably inject MCP or emit structured `code_blob` / `diff_hunk` / `permission_prompts` from raw ANSI output without an explicit contract (e.g., stream-json mode, terminal-block fallback, or optional prompt regexes).
2. **Worktree concurrency vs. dirty-tree checkpoints:**
   - `use_worktree` is currently optional, but if two parallel sessions edit the same repo without worktrees, their file edits and `git diff` checkpoints will collide. Also, plain `git diff` omits untracked new files unless captured via a temporary index or explicit untracked-file manifest.
3. **Auth edge cases & `--lan` dev fallback mismatch:**
   - **Owner bootstrap** is unspecified: how does `roam up` lock in the exact allowed `tailscale_user` on first run (local Tailscale daemon identity, `tsnet` login profile, or `--owner` flag)?
   - **REST CSRF & cookie lifecycle:** `Origin` checking is listed for WS upgrades, but state-changing `POST` endpoints also need `Origin`/CSRF verification, cookie TTL/rotation policy, and explicit handling of revoked devices.
   - **`--lan` dev mode** has no `tsnet`/`WhoIs` and no Let's Encrypt HTTPS—which breaks `Secure` cookies and browser microphone access on non-localhost mobile browsers unless scoped strictly as a dev-only mode with clear rules (e.g., local-only bind + explicit insecure-cookie dev flag).
   - **Workspace path boundary inconsistency:** `node-guard` dropped the workspace jail while `POST /api/v1/projects` and Card 6C still enforce symlink-resolved `workspace_roots`. This needs one clear decision (host boundary without workflow rules).
4. **API resilience, idempotency & retention gaps:**
   - Mobile 5G retries on `POST /sessions`, `/input`, `/handoff`, and `/permission/:perm_id` need `Idempotency-Key` support to avoid duplicate prompts or double-spawned agents.
   - HTTP error format (RFC 9457 `application/problem+json`), pagination strategy (cursor/keyset on `/sessions`, `/projects`, `/events`), and SQLite retention/pruning caps (max event payload size, checkpoint pruning, worktree garbage collection) are not yet specified.
5. **v0.1 scope density:**
   - Shipping `tsnet` + `WhoIs`, all 3 agent adapters (including a custom OpenAI tool-calling loop), built-in MCP server, `drone/go-scm` + 3 forge CLIs, cross-model handoff, dynamic PWA, and a static `site/` in one pass is wide. Clarifying exact v0.1 boundaries (especially PTY structured vs. terminal-stream fallback and OpenAI tool loop scope) will keep the MVP crisp and shippable.

## Recommended topology

Keep the **single-process local Go daemon (`roam`) + embedded React/TS/Vite/Tailwind PWA (`//go:embed`) + separate static `site/`**, with four sharpening adjustments:

1. **Tiered adapter fidelity (honest capabilities per protocol):**
   - **ACP** = Tier-1 structured experience (MCP server injection, rich blocks, native permission callbacks, native session resume).
   - **OpenAI-Compat HTTP** = Tier-1 via a thin, bounded Go tool-calling loop wired directly to the built-in MCP/Tool registry.
   - **CLI / PTY** = Tier-2 universal wrapper (clean mobile terminal/stream block + optional regex/interactive prompt relay + git-diff checkpointing) so *any* CLI like `t3code` or `agy` works immediately via 5 lines of YAML without fragile ANSI scraping.
2. **Safe parallel repo isolation:** Enforce a per-working-tree lease—either default to isolated `git worktree` per session OR lock a working directory to one active writer at a time, and snapshot untracked files alongside `git diff` on checkpoints.
3. **Explicit zero-trust bootstrap & host boundary:** Lock `owner_login` on first `roam up` from the authenticated `tsnet` user profile (stored in SQLite, immutable remotely), enforce `Origin` + `SameSite=Strict` + `WhoIs` across *all* mutating REST and WS routes, keep `workspace_roots` strictly as a host-safety boundary for project discovery/creation (no workflow rules), and isolate `--lan` as an explicit dev-only loopback/LAN flag with warnings.
4. **Hardened mobile contracts:** Standardize RFC 9457 `application/problem+json`, `Idempotency-Key` on mutating `POST` routes, cursor/keyset pagination, and bounded event/checkpoint retention in SQLite WAL.

## Decisions

- Target repository located at `/home/ash/ash/code/roam` (`git init -b main`); remote GitHub connection will be configured manually by the user later.
- Project & CLI name: `roam` (`roam up`).
- Topology & four weakness fixes confirmed by user:
  - Tiered adapter fidelity: ACP and OpenAI-compat HTTP (with a bounded Go tool-calling loop) as Tier-1 structured adapters; CLI/PTY as a Tier-2 universal stream + prompt-relay wrapper via local `agents.yaml`.
  - Parallel repo safety: default mutating sessions to isolated `git worktree` (or enforce a single-writer working-tree lease) and capture untracked files alongside `git diff` in checkpoints.
  - Zero-trust auth bootstrap & boundaries: lock `owner_login` on first `roam up` from `tsnet`, enforce `WhoIs` + `Origin` + `SameSite=Strict` on all mutating REST and WS routes, keep `workspace_roots` strictly as a host-safety path boundary (zero workflow rules), and isolate `--lan` as an explicit dev-only flag.
  - Mobile resilience & storage bounds: require `Idempotency-Key` on mutating `POST` routes, RFC 9457 `application/problem+json` error documents, cursor/keyset pagination, and SQLite event/checkpoint size and retention caps.
- Frontend stack: React + TypeScript + Vite + Tailwind compiled and embedded in the Go binary via `//go:embed`; separate static docs/landing website in `site/`.
- Zero-config voice: v0.1 uses same-model native audio pass-through (when supported) + phone Web Speech API / OS dictation fallback; v0.2 adds optional 1-command auto-downloaded `whisper.cpp` (`roam voice setup`).
