# Roam — Standalone Headless `roam-runner` CLI Binary

## 1. Executive summary and problem statement

External tools in separate repositories (such as the Python `batch-apply` job-application orchestrator) currently hardcode static CLI flags and binary paths for individual LLM agents (`grok`, `agy`) instead of reusing Roam's generic agent/model discovery (`internal/discovery`) and unified adapter layer (`internal/agent` supporting ACP and OpenAI-compatible servers). Extracting a second Go repository right now would introduce multi-repo versioning tax while still being unimportable from Python. Instead, we will ship a lightweight standalone CLI binary (`cmd/roam-runner`) inside the `roam` repository that exposes discovery and single-turn headless agent execution over a stable, versioned JSON stdout contract, published alongside `roam` via `.goreleaser.yaml`.

Non-goals:

- No separate GitHub repository or public Go SDK stabilization yet (`internal/` packages remain internal to `roam`).
- No phone bridge, Tailscale (`tsnet`), SQLite session store, web UI, or interactive PTY features inside `roam-runner`.
- No breaking changes to existing `cmd/roam` CLI behavior, `internal/agent`, `internal/discovery`, or `web/` PWA.
- No edits to the external `batch-apply` repository in this plan (this plan ships the `roam-runner` binary, contract tests, and Python subprocess integration guide).
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| `internal/runner` facade wrapping `internal/discovery` + `internal/agent` with zero `tsnet`/`webui`/`store` imports | Yes | — | Clean seam keeping the runner binary small and decoupled from the phone bridge |
| `roam-runner discover --json` (local OpenAI-compatible servers + CLI ACP agents, optional `~/.roam` config merge) | Yes | — | Lets external tools query live agents and models without hardcoded lists |
| `roam-runner run --json` & `--stream` (single-turn execution via ACP or OpenAI-compatible provider, prompt via flag/file/stdin) | Yes | — | Drop-in subprocess replacement for static CLI runners in Python/TS/shell tools |
| Strict stdout JSON / stderr diagnostics separation and deterministic exit codes (`0`, `1`, `2`, `124`) | Yes | — | Required for reliable machine parsing by orchestrators like `batch-apply` |
| `Makefile` `build-runner` target + `.goreleaser.yaml` multi-binary release archives | Yes | — | Enables `batch-apply` to install only `roam-runner` without cloning `roam` |
| Black-box E2E binary contract tests + `docs/roam-runner.md` Python integration guide | Yes | — | Locks the JSON contract and documents exact subprocess usage |
| Multi-turn persistent sessions (`--resume`) in `roam-runner` | No | Later | `batch-apply` runs fresh one-shot sessions per job; stateless single-turn covers MVP |
| Standalone public Go module extraction | No | Later | Only justified if 2+ independent Go repos import it after the API stabilizes |

## 3. System architecture

`roam-runner` is a second `cmd/` binary inside the `roam` monorepo that links only the headless discovery and agent layers, keeping Tailscale, SQLite, HTTP server, and embedded web UI completely out of its dependency graph.

```mermaid
flowchart LR
    EXT["External Caller\n(batch-apply Python / scripts)"] -->|"subprocess + JSON stdout"| CLI["cmd/roam-runner\n(discover | run)"]
    CLI --> RUN["internal/runner\n(Discover / Run facade)"]
    RUN --> DISC["internal/discovery\n(Scanner + ACP/OpenAI probes)"]
    RUN --> AGT["internal/agent\n(ACP + OpenAI-compatible adapters)"]
    RUN --> CFG["internal/config\n(optional agents/providers YAML)"]
    DISC --> LOCAL["Local CLIs & Ollama/LM Studio"]
    AGT --> LOCAL
```

Trust boundaries:

- **Caller → `roam-runner` CLI**: Local process invocation only; no network listener is opened.
- **Permission guardrail**: By default `--permission-mode deny` denies agent permission prompts so unattended callers cannot accidentally execute privileged tool actions; trusted orchestrators opt into `--permission-mode allow` explicitly.
- **Secrets**: Provider API keys are read only from existing config/env mechanisms in `internal/config` and never echoed to stdout JSON or stderr logs.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Packaging | Second `cmd/roam-runner` binary in existing Go repo | Separate Go library repo | Python `batch-apply` cannot import Go directly; single-repo second binary avoids multi-repo `go.mod` churn while Go's linker strips `tsnet`/`webui`/`sqlite` |
| IPC contract | CLI flags + versioned JSON on `stdout` (`--stream` NDJSON) | Local HTTP daemon / gRPC | Zero background daemon required; matches how `batch-apply` already runs `grok`/`agy` subprocesses |
| Release distribution | Second build + archive in `.goreleaser.yaml` | Manual `go build` only | Publishes prebuilt cross-platform `roam-runner` binaries on every GitHub release |
| Testing | Go unit tests (`-race`) + compiled black-box binary E2E tests | Unit tests only | Proves real CLI flags, exit codes, stdout/stderr separation, and dependency isolation (`go list -deps`) |

## 5. Data models

`roam-runner` is stateless and introduces no SQLite tables or migrations. It reads optional existing `~/.roam/agents.yaml` and `~/.roam/providers.yaml` (when present) via `internal/config` without mutating user config files unless explicitly requested.

```mermaid
erDiagram
    DISCOVER_RESPONSE {
        string schema_version
        string scanned_at
    }
    RUN_REQUEST {
        string agent_id
        string model_id
        string workdir
        string prompt
        string permission_mode
        int timeout_seconds
    }
    RUN_RESPONSE {
        string schema_version
        string status
        string agent_id
        string model_id
        string output
        string error_kind
        string error
        int duration_ms
    }
    RUN_REQUEST ||--|| RUN_RESPONSE : produces
```

## 6. API and event contracts

1. **`roam-runner discover [--config-dir <dir>] [--timeout 6s] [--json]`**
   - **Stdout JSON (`schema_version: "1"`):** `{ "schema_version": "1", "agents": [...], "providers": [...] }` (omitting any secret keys).
   - **Exit codes:** `0` success, `1` scan failure (JSON error object on stdout), `2` invalid flags.
2. **`roam-runner run --agent <id> [--model <id>] [--workdir <dir>] [--prompt <text> | --prompt-file <path>] [--timeout 10m] [--permission-mode deny|allow] [--stream] [--json]`**
   - Prompt reads from `--prompt`, `--prompt-file`, or `stdin` (mutually validated; missing prompt exits `2`).
   - **Stdout JSON (default):** `{ "schema_version": "1", "status": "completed|failed|timeout", "agent": "<id>", "model": "<id>", "output": "<final assistant text>", "error_kind": "<optional ErrorKind>", "error": "<optional message>", "duration_ms": 1234 }`.
   - **Stdout NDJSON (`--stream`):** One JSON event line per normalized `agent.AgentEvent` (`event.chunk`, `event.status`, `event.error`) terminated by a final `event.result` line containing the `RunResponse` summary.
   - **Exit codes:** `0` completed, `1` agent/runtime failure, `2` invalid flags / unknown agent or model, `124` timeout.
3. **`roam-runner --version`**
   - Prints binary version string and exits `0`.

## 7. Errors and resilience

- **Bounded timeouts:** Discovery defaults to `6s` (`ProbeTimeout: 500ms`, `ACPProbeTimeout: 5s`), matching `cmd/roam/up_discovery.go`. Run defaults to `10m` and cancels the provider context + calls `provider.Stop` cleanly on timeout or `SIGINT`/`SIGTERM`, returning exit code `124`.
- **No stdout corruption:** All diagnostic logs write exclusively to `stderr` so `stdout` is always valid JSON/NDJSON.
- **Missing config resilience:** When `--config-dir` / `~/.roam` does not exist, `discover` and `run` still work using live auto-discovered agents/providers rather than failing.
- **Provider cleanup:** Always stops spawned ACP child processes on completion, error, or signal so `batch-apply` parallel workers never leak orphan processes.

## 8. Testing

- **Unit tests (`internal/runner`):** Fake `discovery` scanner and fake `agent.AgentProvider` covering discovery merge, missing config dir, model validation, ACP/OpenAI single-turn output aggregation, permission allow/deny handling, timeout cancellation + `Stop` cleanup, and secret redaction. Command: `go test -race ./internal/runner/...`.
- **Dependency isolation check:** Automated test/command verifying `go list -deps ./cmd/roam-runner` contains **no** `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui`.
- **Black-box binary E2E tests (`cmd/roam-runner`):** Compiles real `roam-runner` binary and runs `discover --json`, `run --json`, `run --stream`, stdin/prompt-file inputs, unknown agent (exit `2`), timeout (exit `124`), and verifies stdout parses cleanly as JSON. Command: `go test -race ./cmd/roam-runner/...`.
- **Connected features check:** Existing `cmd/roam`, `internal/agent`, and `internal/discovery` must remain green with zero behavior regressions. Command: `go test -race ./cmd/roam/... ./internal/agent/... ./internal/discovery/...` and `make build && make build-runner`.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Create internal/runner facade for headless discovery and single-turn execution | — | Pure Go wrapper over `internal/discovery`, `internal/agent`, `internal/config`; zero `tsnet`/`webui`/`store` deps |
| task-002 | Implement cmd/roam-runner standalone CLI with JSON and NDJSON contracts | task-001 | `discover`, `run`, `--version`, strict stdout/stderr split, exit codes `0/1/2/124`, dep isolation test |
| task-003 | Add roam-runner build target to Makefile and GoReleaser config | task-002 | `make build-runner` + `.goreleaser.yaml` second build/archive without altering `roam` release |
| task-004 | Add black-box roam-runner E2E tests and batch-apply consumer guide | task-002 | Compiled binary contract tests against stub ACP/OpenAI servers + `docs/roam-runner.md` |

## 10. Security and compliance

- **In scope:** Never echo API keys/tokens into stdout JSON or stderr logs; default `--permission-mode deny` prevents unintended tool approval; clean child-process teardown prevents orphan agent processes.
- **Out of scope:** Network authentication/TLS (no network listener in `roam-runner`); remote multi-tenant isolation.

## 11. Rollout and operations

- **Build locally:** `make build-runner` outputs `bin/roam-runner`.
- **Release:** Tagging a release runs `.goreleaser.yaml`, publishing both `roam` and `roam-runner` archives for Linux/macOS/Windows (`amd64`/`arm64`).
- **Rollback:** `roam-runner` is purely additive; removing `cmd/roam-runner` and `internal/runner` leaves `cmd/roam` untouched.
