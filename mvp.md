# MVP Plan, Architecture & $0 Strategy

## 1. The Product Vision (1 Sentence)
> A local-first, zero-rules **Bridge** (single Go binary + embedded mobile PWA + public docs website) that links **any** LLM/coding agent with **any** VCS/Git forge and your local codebases — letting you continue any kind of development work from your phone over Tailscale, effortlessly and privately.

*(This is **not** a mobile IDE/file-tree editor and imposes **no predefined workflows or rules**. It is the fastest, cleanest link between your phone, your models, and your local codebases.)*

---

## 2. Open-Ended Work (No Defined Rules)

Instead of hardcoding fixed workflows, risk rules, or rigid modes, the daemon acts as a **direct bridge + composable local MCP/Tool host** connecting your phone to whichever model/agent and codebase you pick:
- Talk or type freely to any connected model/agent (`claude`, `codex`, `agy`, `grok`, `t3code`, `ollama`, etc.) across any local repo or Git forge.
- The model dynamically uses exposed `VCS`, `Forge`, `Skill`, and `UI Block` tools to do *whatever* you ask—summarize a PR, display a focused file blob or diff on your phone, debug an issue, scaffold a new repo, run a skill, or push changes.
- Any permission prompt requested by the agent itself is relayed live to your phone for 1-tap Allow/Deny.
- Work across multiple local projects and parallel sessions simultaneously.

---

## 3. Five Non-Negotiable Architecture Pillars

### 1. Fault Tolerance & Resumable Execution (Checkpoint / Resume)
If a model runs out of tokens, hits a rate limit, loses network, or crashes mid-task, the session **resumes from where it stopped — never from scratch**:
- **Durable Event & Checkpoint Ledger (SQLite WAL):** Every prompt, tool call, agent output chunk, approval decision, and git commit/patch checkpoint is persisted incrementally in SQLite.
- **Worktree State Preservation:** Because each session runs in its own `git worktree`, all partial file edits survive crashes intact.
- **Native Resume + Cross-Model Handoff:**
  - *Same-agent resume:* Captures native agent session IDs (ACP session restore / CLI `--resume` flags) when available.
  - *Cross-provider fallback:* If Provider A runs out of tokens, you can switch the paused session to Provider B (e.g., Claude → Codex or Ollama) and resume with an automatically compiled **checkpoint brief** (original goal + completed steps + current `git diff` + last error).

### 2. Customizability (Agents, Connections, VCS, Models & Skills)
Everything plugs into small Go interfaces backed by declarative local config files:
- **`AgentProvider` (3 Universal Protocols):**
  1. **ACP Adapter (`github.com/coder/acp-go-sdk`):** JSON-RPC 2.0 over `stdio` for structured tool calls, session resume, and permission callbacks (Claude Code, Codex, Gemini CLI, OpenCode, Goose).
  2. **CLI / PTY Template Adapter (`creack/pty` + `os/exec`):** Wraps *any* local CLI agent (`agy`, `grok`, `t3code`, `aider`, custom scripts) via a ~5–10 line `agents.yaml` entry — zero Go code changes.
  3. **OpenAI-Compatible HTTP Adapter:** One standard `net/http` client covers **Ollama**, **LM Studio**, **llama.cpp**, **Groq**, **OpenRouter**, **LiteLLM**, **Gemini**, and **OpenAI** via `providers.yaml` (`baseUrl`, `apiKeyEnv`, `models`).
- **`VCS` (Local Version Control):** `Status()`, `Diff()`, `WorktreeCreate/Remove()`, `Commit()`, `Push()`, `Revert()`. Implemented with `git` CLI first; extensible to `jj` (Jujutsu) and `hg`.
- **`Forge` (Remote Git Hosts):** Thin 6-method interface (`ListPRs`, `GetPR`, `Diff`, `Comment`, `Checks`, `Merge`) backed by **`github.com/drone/go-scm`** (GitHub, GitLab, Bitbucket, Gitea/Forgejo, Gogs) plus optional zero-token local CLI drivers (`gh`, `glab`, `tea`).
- **Skill Registry & Manager:** Auto-discovers local skills/commands across projects and `~/.agents/skills`, lets users add/enable/inspect skills, and triggers them by tap or voice.
- **Pluggable `Channel` Interface (Post-v0.1):** Embedded PWA is the primary UI; optional notification/kickoff adapters (e.g., Telegram via long-polling) can plug in later without changing core logic.

### 3. Security (Strict Owner-Only Tailscale Lock)
No one outside your private Tailscale identity can ever reach or control your machine (detailed in [connection_note_phast_one.md](file:///home/ash/ash/The%20ideas%20that%20I%20want%20to%20make/most_important/connection_note_phast_one.md)):
1. **Zero Public Exposure:** Bind *only* to embedded `tsnet` (never `0.0.0.0` public internet); Tailscale Funnel disabled.
2. **Owner-Only `WhoIs` Lock:** Every HTTP/WebSocket request verifies `lc.WhoIs(r.Context(), r.RemoteAddr)` and rejects shared/tagged nodes or any user other than the owner (`403 Forbidden`).
3. **One-Time QR Pairing + Device Sessions:** 5-minute 32-byte one-time pairing token (SHA-256 hashed in SQLite), burned on scan, issuing an `HttpOnly; Secure; SameSite=Strict` cookie + WebSocket `Origin` check + instant CLI revocation (`./daemon devices revoke <id>`).
4. **Host & Secret Isolation:**
   - **Local-Only Config:** `agents.yaml` / `providers.yaml` cannot be modified from the remote phone UI.
   - **Secret Isolation:** API keys live in OS keychain or env vars only — never sent to the browser or written to logs.
   - **Native Permission Relay:** Any permission prompt requested by the agent itself is forwarded live to your phone for 1-tap Allow/Deny (no hardcoded workflow rules imposed by the bridge).

### 4. Zero-Pain Ease of Use (One-Command Setup)
No Docker, no PostgreSQL, no port forwarding, no manual YAML editing just to get started:
- **One Command on Laptop:** Run `./daemon up` (single compiled Go binary).
- **Auto-Discovery on First Run:** Automatically detects:
  - Installed CLI coding agents on `$PATH` (`claude`, `codex`, `agy`, `grok`, `aider`, `opencode`, etc.)
  - Running local LLM servers (`Ollama` on `:11434`, `LM Studio` on `:1234`, `llama.cpp`)
  - Already-authenticated Git CLIs (`gh`, `glab`, `tea`) and local Git repos inside chosen workspace folders
- **Simple Guided Additions:** Interactive CLI (`./daemon provider add`, `./daemon agent add`) tests the connection and saves clean config automatically.
- **Phone Connection:** Tailscale on phone + scan terminal QR code → embedded HTTPS PWA opens immediately.

### 5. Performance (Fast Backend & Fast Frontend)
- **Backend (Go):**
  - Single native binary with low memory footprint and true goroutine concurrency for parallel projects/sessions.
  - Embedded **SQLite (`modernc.org/sqlite`, zero CGO) in WAL mode** with indexed session/event queries and `busy_timeout`.
  - **Chunked, backpressure-safe WebSocket streaming** with ring buffers and `last_event_id` incremental catch-up (reconnecting on flaky mobile 5G never re-downloads full logs).
  - **On-demand diff & blob streaming** — fetches only the specific file blob or hunk requested by the model instead of loading full repos.
- **Frontend (Embedded PWA — React + TypeScript + Vite + Tailwind):**
  - Pre-compressed static assets (`//go:embed`, Brotli/Gzip) served over local WireGuard latency.
  - Dynamic rich block renderer (text, focused code blobs, diffs, live logs, 1-tap native Allow/Deny prompts), virtualized streams, and optimistic UI — never rendering full file trees or cramped raw terminals.

---

## 4. Why Embedded SQLite Instead of PostgreSQL + River for MVP

- **Zero-Friction Adoption:** Pure-Go SQLite (`modernc.org/sqlite`) compiles into **one single binary** (`./daemon up`) — no database server, Docker, or Redis required.
- **Fast Local Concurrency:** Go goroutines + channels + SQLite WAL tables handle multiple concurrent local agent sessions, checkpoints, and audit trails cleanly.
- **Clean Upgrade Path:** Persistence sits behind a small Go `Store` interface (`Projects`, `Sessions`, `Events`, `Checkpoints`, `Devices`, `Approvals`) so PostgreSQL + River can be swapped in later for multi-user/cloud deployments without changing business logic.
- **$0 Instant Tests:** `:memory:` SQLite and `t.TempDir()` make `go test` run in milliseconds.

---

## 5. Monorepo Layout (App + Public Website)

```text
<project-name>/
├── cmd/daemon/          # Single Go binary CLI (up | provider | agent | skill | devices)
├── internal/
│   ├── agent/           # AgentProvider interface: ACP + PTY/YAML + OpenAI-compat
│   ├── vcs/             # Local git + worktree lifecycle manager
│   ├── forge/           # Forge interface: drone/go-scm + gh/glab/tea CLI drivers
│   ├── session/         # Concurrent session runner, checkpoints/resume, approval gate
│   ├── skill/           # Local skill discovery & execution
│   ├── voice/           # Native audio pass-through + optional local OpenAI-compat STT (no hardcoded vendor)
│   ├── store/           # SQLite (WAL) behind Store interface
│   ├── config/          # Auto-discovery + declarative YAML + keychain secret lookup
│   └── server/          # chi HTTP + WebSockets + tsnet (WhoIs + QR pairing)
├── web/                 # Embedded Mobile-First PWA (compiled & embedded via //go:embed)
└── site/                # Public Project Website & Docs (GitHub/Cloudflare Pages)
```

---

## 6. MVP Rollout Scope

### v0.1 — Core Single Binary + Embedded Mobile PWA + Public Website
1. **Daemon Core & Zero-Trust Security:** `chi` + `coder/websocket` + SQLite WAL + `tsnet` HTTPS + `WhoIs` owner lock + 5-min 1-time QR pairing + `--lan` dev fallback.
2. **One-Command Auto-Discovery:** `./daemon up` scans `$PATH` agents, Ollama/LM Studio, `gh`/`glab`, and local repos automatically.
3. **Fault-Tolerant Multi-Session Engine:** Concurrent sessions across multiple local projects with optional `git worktree` isolation, SQLite checkpoints, native resume, and **cross-model handoff** on token limits or crashes.
4. **Universal Bridge & Built-In MCP Tools:** ACP + PTY/YAML + OpenAI-compat adapters, `VCS` + `Forge` (`drone/go-scm` + `gh`/`glab`/`tea`), local skill discovery, and native permission prompt relay — zero predefined workflow rules.
5. **Fast Mobile PWA (`web/` — React + TS + Vite + Tailwind):** Multi-project session switcher, zero-config voice (same-model native audio + phone Web Speech API / OS dictation fallback), dynamic rich block renderer (text, code blobs, diffs, live logs, 1-tap Allow/Deny, 1-tap Resume/Switch Model).
6. **Public Project Website (`site/`):** Clean landing page, 1-command install guide, security model, and custom YAML docs.

### v0.2 — Native Mobile Companion, Optional Local Voice & Channels
- **1-Command Local Whisper (`./daemon voice setup`):** Optional auto-installer that detects OS/CPU, downloads a prebuilt `whisper.cpp` binary + quantized model (SHA-256 verified) with repo-symbol prompting for high-accuracy offline transcription on text-only CLIs — zero manual compiling or YAML config.
- **Expo / React Native** app adding Face ID / Touch ID gated merges, native push notifications, and offline voice command queueing.
- Optional **Telegram Channel Adapter** (long-polling, no public server) for push alerts & deep-link handoffs.

### Post-MVP (`ROADMAP.md`)
- Audio PR Briefings ("Commute Mode" TTS), localhost dev-server preview proxy, `jj`/`hg` VCS drivers, and PostgreSQL + River multi-user/cloud mode.

---

## 7. $0 Testing Matrix (No Credit Card, No Cloud)

| Layer | Free Testing Strategy |
| :--- | :--- |
| **CLI / ACP Agents** | Live testing with `agy`, `grok`, `claude`/`codex` ACP adapters + deterministic `testdata/fake-agent` (including simulated mid-run crash & token-limit tests for checkpoint/resume) in CI. |
| **Local LLMs** | **Ollama** (`http://localhost:11434/v1`) with lightweight models (`qwen2.5-coder:3b`, `llama3.2:3b`). |
| **Cloud APIs (No Card)** | **Google AI Studio Free Tier**, **OpenRouter `:free`** models, or any OpenAI-compatible endpoint you already use. |
| **Unit / CI API Tests** | Go `net/http/httptest` + recorded fixtures + `:memory:` SQLite. |
| **VCS & Git Forges** | Local `git` + worktrees in `t.TempDir()`, local **Forgejo/Gitea** via Docker Compose for E2E PR/merge tests, plus free GitHub/GitLab/Bitbucket repos. |
| **Networking** | **Tailscale Free Personal Plan** via `tsnet` + `--lan` fallback. |
| **Website & Mobile** | Embedded PWA in any phone browser (v0.1), static `site/` on GitHub/Cloudflare Pages ($0). |

---

## 8. Estimated Timeline

- **Week 1 — Go Core, Security & Auto-Discovery:** `chi` HTTP/WS server, SQLite WAL `Store`, `tsnet` + `WhoIs` + QR pairing, first-run auto-discovery CLI (`./daemon up`).
- **Week 2 — Fault-Tolerant Session Engine & Universal Adapters:** `AgentProvider` (ACP + PTY/YAML + OpenAI-compat), optional `git worktree` isolation, checkpoints + native resume + cross-model handoff, built-in MCP tool bridge & skill discovery.
- **Week 3 — Multi-Forge, Fast Embedded PWA & Public Website (v0.1 Launch):** `VCS` + `Forge` (`drone/go-scm` + `gh`/`glab`), voice pass-through, React/TS/Vite/Tailwind embedded PWA (`web/`) with dynamic rich block rendering, and static docs site (`site/`).
- **Week 4 — Polish & v0.2 Prep:** End-to-end fault-tolerance & security verification, single-binary releases, and 60-second launch demo.
