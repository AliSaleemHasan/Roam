# MVP Plan, Architecture & $0 Strategy

## 1. The Product Vision (1 Sentence)
> A local-first, **voice-first** bridge (single Go binary + embedded mobile PWA + public docs website) that lets you talk to and steer **any** local coding agent or LLM on your computer from your phone over Tailscale — effortlessly, privately, and with zero custom per-service integrations.

*(This is **not** a mobile IDE/file-tree editor, **not** a GitHub/GitLab client, and imposes **no predefined workflows or rules**. External services like GitHub, GitLab, Slack, Telegram, Jira, or databases belong to the agents and models via **MCP** — Roam stays a fast, focused voice-and-text bridge between your phone, your local agents/models, and your local codebases.)*

---

## 2. Voice-First, Open-Ended Work (MCP-First Boundary)

Instead of hardcoding fixed workflows, custom Git forge drivers, or chat-channel adapters, Roam stays focused on one job:
- **Voice-First Control ($0, Same Connected Model):** Speak naturally from your phone directly over your local connection to the **same model/agent you already chose and connected with** — zero paid third-party speech-to-text or voice APIs. Audio-capable models receive native audio pass-through directly; text-only agents use free on-device phone dictation (Web Speech / OS dictation) or optional free local offline Whisper STT.
- **Exact Model Lists, Zero Per-Agent Hacks:** Automatically discover local OpenAI-compatible servers (`GET /v1/models`) and installed ACP agents' real `availableModels` on `roam up`, showing each agent's **exact** model list in the phone UI (never a fake `"default"` placeholder).
- **External Integrations via MCP:** Agents and models already connect to GitHub, GitLab, Slack, Telegram, Linear, etc. through MCP servers. Roam passes configured `MCPServers` straight through to ACP agents and exposes only local workspace/UI capabilities — no custom Forge or Channel layers inside Roam.
- **Native Permission Relay:** Any permission prompt requested by an agent is relayed live to your phone for 1-tap Allow/Deny.
- **Parallel Local Projects:** Work across multiple local projects and concurrent sessions simultaneously.

---

## 3. Five Non-Negotiable Architecture Pillars

### 1. Fault Tolerance & Resumable Execution (Checkpoint / Resume)
If a model runs out of tokens, hits a rate limit, loses network, or crashes mid-task, the session **resumes from where it stopped — never from scratch**:
- **Durable Event & Checkpoint Ledger (SQLite WAL):** Every prompt, tool call, agent output chunk, approval decision, and git commit/patch checkpoint is persisted incrementally in SQLite.
- **Optional Local Worktree Isolation:** Each session can run in its own local `git worktree` (toggleable with `--worktree=false`) so partial edits survive crashes intact.
- **Native Resume + Cross-Model Handoff:**
  - *Same-agent resume:* Captures native agent session IDs (ACP session restore) when available.
  - *Cross-provider fallback:* Switch a paused session to another agent/model and resume with an automatically compiled **checkpoint brief** (original goal + completed steps + current local `git diff` + last error).

### 2. Minimal, Protocol-Driven Extensibility (No Per-Tool Glue)
Everything plugs into a tiny set of universal protocols backed by declarative local YAML files:
- **`AgentProvider` (3 Universal Protocols):**
  1. **ACP Adapter (JSON-RPC 2.0 over `stdio`):** Structured tool calls, native `availableModels` discovery, `session/set_model`, session resume, MCP server pass-through, and permission callbacks for any ACP-compatible agent (`claude`, `codex`, `gemini`, `agy`, `cursor`, `opencode`, `goose`, etc.).
  2. **CLI / PTY Adapter (`creack/pty` + `os/exec`):** Wraps any terminal-only CLI agent via `agents.yaml` with zero Go code changes.
  3. **OpenAI-Compatible HTTP Adapter:** One standard `net/http` client covers **Ollama**, **LM Studio**, **llama.cpp**, **vLLM**, **OpenRouter**, **LiteLLM**, **Gemini**, and **OpenAI** via `providers.yaml` (`base_url`, `api_key_env`, `models`).
- **Local `VCS` (Optional Local Git Only):** Local `git` status, on-demand diff hunks for the phone diff drawer, and optional worktree isolation. No remote GitHub/GitLab/Bitbucket API drivers inside Roam.
- **Skill Registry:** Auto-discovers local skills/commands across projects and `.agents/skills`.
- **Voice Pipeline ($0, No External Voice Services):** Sends voice directly over the local connection to the same selected model/agent (native audio pass-through when the connected model supports audio; free on-device phone dictation or optional local offline Whisper when text-only). Never requires a paid third-party speech-to-text or voice service.

### 3. Security (Strict Owner-Only Tailscale Lock)
No one outside your private Tailscale identity can ever reach or control your machine:
1. **Zero Public Exposure:** Bind *only* to embedded `tsnet` (never public internet); Tailscale Funnel disabled.
2. **Owner-Only `WhoIs` Lock:** Every HTTP/WebSocket request verifies `lc.WhoIs(r.Context(), r.RemoteAddr)` and rejects shared/tagged nodes or any user other than the owner (`403 Forbidden`).
3. **One-Time QR Pairing + Device Sessions:** 5-minute 32-byte one-time pairing token (SHA-256 hashed in SQLite), burned on scan, issuing an `HttpOnly; Secure; SameSite=Strict` cookie + WebSocket `Origin` check + instant CLI revocation (`roam devices revoke <id>`).
4. **Secret Isolation:** API keys live in OS keychain or environment variables only — never stored inline in YAML, sent to the browser, or written to logs.

### 4. Zero-Pain Ease of Use (One-Command Setup for Non-Technical Users)
No Docker, no PostgreSQL, no port forwarding, no manual YAML editing just to get started:
- **One Command on Computer:** Run `roam up` (single compiled Go binary).
- **Auto-Discovery & YAML Sync on Every `roam up`:** Automatically detects:
  - Running local LLM servers (`Ollama` on `:11434`, `LM Studio` on `:1234`) and their exact `/v1/models` lists
  - Installed CLI coding agents on `$PATH`, querying real `availableModels` generically via ACP where supported
  - Merges into `agents.yaml` and `providers.yaml` without overwriting manual user overrides
- **Guided Phone Fallback:** If nothing is running yet or a server is on a custom port, the phone UI provides one-tap **"Scan again"** and quick presets (Ollama, LM Studio, Custom URL) with live reload — no restart or YAML editing required.
- **Phone Connection:** Tailscale on phone + scan terminal QR code → embedded HTTPS PWA opens immediately.

### 5. Performance (Fast Backend & Fast Frontend)
- **Backend (Go):**
  - Single native binary (`CGO_ENABLED=0`) with true goroutine concurrency for parallel projects/sessions.
  - Embedded **SQLite (`modernc.org/sqlite`) in WAL mode** with indexed queries and `busy_timeout`.
  - **Chunked, backpressure-safe WebSocket streaming** with ring buffers and `last_event_id` incremental catch-up.
  - **On-demand diff streaming** — fetches only requested file diffs instead of full repos.
- **Frontend (Embedded PWA — React + TypeScript + Vite + Tailwind):**
  - Pre-compressed static assets (`//go:embed`, Brotli/Gzip) served over local WireGuard latency.
  - Structured rich block renderer (text, code blobs, diffs, live logs, 1-tap Allow/Deny prompts) and voice input bar — never rendering full file trees or cramped raw terminals.

---

## 4. Why Embedded SQLite Instead of PostgreSQL + River for MVP

- **Zero-Friction Adoption:** Pure-Go SQLite (`modernc.org/sqlite`) compiles into **one single binary** (`roam up`) — no database server, Docker, or Redis required.
- **Fast Local Concurrency:** Go goroutines + channels + SQLite WAL tables handle multiple concurrent local agent sessions, checkpoints, and audit trails cleanly.
- **Clean Upgrade Path:** Persistence sits behind a small Go `Store` interface so external databases can be swapped in later if ever needed.
- **$0 Instant Tests:** `:memory:` SQLite and `t.TempDir()` make `go test` run in milliseconds.

---

## 5. Monorepo Layout (App + Public Website)

```text
roam/
├── cmd/roam/            # Single Go binary CLI (up | init | provider | agent | devices)
├── internal/
│   ├── agent/           # AgentProvider interface: ACP + PTY + OpenAI-compat
│   ├── vcs/             # Local git diff & optional worktree lifecycle manager
│   ├── mcp/             # Local MCP tool registry for OpenAI-compat loop (workspace/UI tools only)
│   ├── session/         # Concurrent session runner, checkpoints/resume, approval gate
│   ├── skill/           # Local skill discovery
│   ├── discovery/       # Local model server (/v1/models) & PATH/ACP agent discovery
│   ├── store/           # SQLite (WAL) behind Store interface
│   ├── config/          # Declarative YAML + keychain/env secret lookup
│   ├── transport/       # Embedded tsnet + --lan dev transport
│   └── server/          # chi HTTP + WebSockets + live capabilities
├── web/                 # Embedded Mobile-First PWA (voice-first UI, //go:embed)
└── site/                # Public Project Website & Docs (GitHub/Cloudflare Pages)
```

---

## 6. MVP Rollout Scope

### v0.1 — Voice-First Single Binary + Embedded Mobile PWA + Public Website
1. **Daemon Core & Zero-Trust Security:** `chi` + `coder/websocket` + SQLite WAL + `tsnet` HTTPS + `WhoIs` owner lock + 5-min 1-time QR pairing + `--lan` dev fallback.
2. **Automatic Discovery & Live Setup:** `roam up` auto-discovers local OpenAI-compatible servers and installed agents with their real model lists, syncs `agents.yaml` / `providers.yaml`, and supports one-tap rescan and preset connection from the phone UI.
3. **Fault-Tolerant Multi-Session Engine:** Concurrent sessions across local projects with optional `git worktree` isolation, SQLite checkpoints, native resume, and cross-model handoff.
4. **Lean Protocol Bridge (No Custom Forges/Channels):** ACP (with `MCPServers` pass-through and exact model selection) + PTY + OpenAI-compat adapters, local `git` diff viewer, local skill discovery, and native permission prompt relay.
5. **Voice-First Mobile PWA (`web/`):** Push-to-talk / continuous voice input bar (native audio pass-through + phone Web Speech / OS dictation), exact Agent & Model dropdowns, dynamic rich block renderer, 1-tap Allow/Deny, and 1-tap Resume/Switch Model.
6. **Public Project Website (`site/`):** Clean landing page, cross-platform install guide, security model, and configuration docs.

### v0.2 — Dedicated Voice-Command Experience & Local Offline STT
- **Hands-Free Voice Command Mode:** Continuous listen / wake-to-talk session steering, spoken status summaries (TTS), and voice-confirmed permission prompts ("allow" / "deny").
- **1-Command Local Whisper (`roam voice setup`):** Optional auto-installer downloading a prebuilt `whisper.cpp` binary + quantized model (SHA-256 verified) with repo-symbol prompting for accurate offline transcription on text-only agents.
- **Native Mobile Companion (Expo / React Native):** Background audio capture, offline voice command queueing, and native push alerts.

### Post-MVP (`ROADMAP.md`)
- Commute-mode audio briefings (TTS), localhost dev-server preview proxy, and `jj`/`hg` local VCS drivers.

---

## 7. $0 Testing Matrix (No Credit Card, No Cloud)

| Layer | Free Testing Strategy |
| :--- | :--- |
| **CLI / ACP Agents** | Live testing with local ACP/PTY agents + deterministic `testdata/fake-agent` (including ACP `availableModels`, `session/set_model`, mid-run crash, and token-limit tests) in CI. |
| **Local LLMs** | **Ollama** (`http://localhost:11434/v1`) or **LM Studio** (`http://localhost:1234/v1`) with lightweight local models. |
| **Cloud APIs (Optional, No Card)** | Free-tier OpenAI-compatible endpoints (e.g., Google AI Studio, OpenRouter `:free`). |
| **Unit / CI API Tests** | Go `net/http/httptest` + recorded fixtures + `:memory:` SQLite. |
| **Local VCS** | Local `git` + worktrees in `t.TempDir()`. |
| **Networking** | **Tailscale Free Personal Plan** via `tsnet` + `--lan` fallback. |
| **Website & Mobile** | Embedded PWA in any phone browser (v0.1), static `site/` on GitHub/Cloudflare Pages ($0). |
