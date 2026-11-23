# Lean Tech Stack & Lightweight Framework Choices

## 1. Backend API & Orchestrator — **Go + `chi` (or stdlib `net/http`)**
- **Why Go:** Single language for the entire backend, true multi-threaded concurrency (goroutines), memory-safe, and compiles to a tiny, fast binary.
- **Why `chi`:** Minimalist, zero-dependency router built directly on Go's standard `net/http` library—no heavy framework bloat or lock-in. *(Alternative: `Gin` if you want built-in JSON validation and more out-of-the-box middleware.)*

## 2. Persistence, Audit Trail & Job State — **Embedded SQLite (`modernc.org/sqlite`)** *(MVP)*
- **Why SQLite (instead of PostgreSQL + River for MVP):** Keeps the entire daemon as a **single zero-dependency binary** (`./daemon up`) — no PostgreSQL installation, Docker container, Redis, or RabbitMQ required for a developer to try the tool.
- **Pure Go (Zero CGO):** `modernc.org/sqlite` compiles cleanly across macOS, Linux, and Windows without needing a C compiler.
- **Simple Local Concurrency:** Go goroutines + channels + a lightweight SQLite-backed job/event table handle single-machine agent runs, retries, and full audit trails cleanly.
- **Clean Upgrade Path (v2 / Cloud Mode):** Hide persistence behind a Go `Store` interface so **PostgreSQL + River** can be swapped in later if you add multi-user or hosted cloud runners.

## 3. Local Runner Daemon & Agent Adapters — **Go + `tsnet` + WebSockets + `creack/pty`**
- **Why:** Compiles to a single executable with zero runtime dependencies (users don't need Node or Python installed locally).
- **Networking:** Embeds Tailscale's native Go library (`tsnet`) for encrypted, zero-config peer-to-peer networking with automatic HTTPS (`ListenTLS`), plus a plain LAN fallback for local Wi-Fi testing.
- **Agent Adapters:** Uses `creack/pty` + `os/exec` to wrap any local CLI agent (`agy`, `grok`, `claude`, `codex`, `aider`), JSON-RPC over stdio for ACP agents, and standard `net/http` for OpenAI-compatible APIs (Ollama, Groq, OpenRouter, Gemini).
- **Real-Time Streaming:** Uses lightweight Go WebSockets (`coder/websocket` or `gorilla/websocket`) to stream live agent output, terminal logs, approval prompts, and diffs to the phone.

## 4. PR Metadata & Code Diffs — **`drone/go-scm` + Local `git` CLI**
- **Why (No Tree-sitter / Python service):** Eliminates an entire microservice and language from the MVP.
- **Multi-Forge in One Library:** `github.com/drone/go-scm` provides a single unified Go API for GitHub, GitLab, Bitbucket, Gitea/Forgejo, and Gogs.
- **Local VCS:** Runs `git diff` / `git status` / `git revert` locally inside the Go daemon behind a `VCS` interface (extensible to `jj` / `hg`), applies deterministic Risk Radar rules first, and optionally passes hunks to an LLM for mobile-friendly summaries.

## 5. Mobile Client — **Embedded Mobile Web UI / PWA (v0.1) → React Native + Expo (v0.2)**
- **v0.1 (Fast Launch & Zero Install Friction):** A lightweight mobile-first web UI embedded directly inside the Go binary using `//go:embed`, served over HTTPS via `tsnet`. Anyone can open it on their phone browser immediately after scanning a terminal QR code.
- **v0.2 (Native App):** TypeScript (**React Native + Expo**), leveraging existing React/TypeScript/Expo skills to add Face ID / Touch ID gated merges, native push notifications, and offline voice queueing.

## 6. Optional Future Add-On — **C++ (`whisper.cpp`)**
- **Why:** Can be added later via FFI/JNI for offline, on-device voice transcription without complicating the core Go backend.
