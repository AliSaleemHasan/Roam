# Auto-configured agents and local models on roam up — implementation plan

## 1. Executive summary and problem statement

When a user runs `roam up` on a fresh machine (over Tailscale or `--lan`) and pairs their phone, the Agent and Model dropdowns in the session form are disabled because `roam up` only loads static `agents.yaml` and `providers.yaml` files and discards the results of its `DiscoveryCache`. Even though `internal/discovery` already probes local Ollama (`localhost:11434/v1/models`), LM Studio (`localhost:1234/v1/models`), and CLI agents on `PATH`, those results are never merged, persisted, or served by `/api/v1/capabilities`. We will make every `roam up` automatically discover local model servers and installed CLI agents, assign a universal `"default"` model sentinel to CLI agents without per-agent scraping, persist the merged `agents.yaml` and `providers.yaml` atomically, wire them into the live server and `SessionEngine`, and give non-technical users a one-tap "Scan again" and preset-based "Connect model server" flow in the web UI with zero restart required.

- Do not write per-agent model scrapers, CLI flag parsers, or hardcoded vendor model tables for individual CLIs (`agy`, `grok`, `cursor`, `claude`, `codex`, etc.).
- Do not add a second database table or catalog store beside `agents.yaml` and `providers.yaml`.
- Do not accept or persist raw API keys in YAML or HTTP request bodies (`api_key_env` remains an environment variable name; local servers require no key).
- Do not re-introduce free-text Agent or Model inputs in `NewSessionForm`.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Auto-discover Ollama, LM Studio, and known CLI agents on every `roam up` | yes | — | Eliminates empty disabled selects on fresh setups |
| Universal `"default"` model sentinel for discovered CLI agents without explicit `models` | yes | — | Works for every CLI agent without per-agent customization; ACP/PTY adapters already use the CLI's own model |
| Merge without clobbering user YAML overrides; refresh live local provider model lists | yes | — | Preserves manual config while picking up newly pulled local models |
| Persist merged `agents.yaml` and `providers.yaml` atomically on `roam up` | yes | — | Makes discovered configuration transparent and editable on disk |
| Thread-safe live catalog reload in HTTP handlers and `SessionEngine` | yes | — | Lets users rescan or connect a server without restarting `roam up` |
| `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` | yes | — | Powers one-tap refresh and guided connection from the phone UI |
| Non-technical UI card: "Scan again" + quick presets (Ollama, LM Studio, Custom URL) | yes | — | Handles machines where no server was running at startup or a custom port is used |
| Probing arbitrary non-OpenAI proprietary agent APIs | no | yes | Out of scope; OpenAI `/models` and CLI `"default"` cover local models and all CLIs uniformly |
| Background periodic polling of `localhost:11434` / `1234` | no | yes | Startup scan plus one-tap "Scan again" avoids unnecessary background traffic |

## 3. System architecture

On `roam up`, the daemon loads existing YAML from the config directory, runs a bounded parallel discovery scan (`internal/discovery`), merges discovered entries with user config via `discovery.MergeBundle`, writes validated `agents.yaml` and `providers.yaml` atomically when changed, and initializes a thread-safe live catalog shared by the HTTP API and `SessionEngine`. From the paired browser/phone, `GET /api/v1/capabilities` reads the live catalog. If nothing is running yet or the user wants to add another OpenAI-compatible server, the UI offers a one-tap "Scan again" (`POST /api/v1/capabilities/rescan`) and a preset-driven "Connect model server" form (`POST /api/v1/providers`), both of which persist validated YAML and atomically swap the live catalog and engine providers in place.

```mermaid
flowchart LR
  up[roam up startup]
  scan[Discovery Scanner]
  merge[MergeBundle + Atomic YAML Write]
  yaml[agents.yaml / providers.yaml]
  cat[Live Catalog + Engine Providers]
  api[HTTP API: capabilities / rescan / providers]
  ui[Phone / Web UI: Selects + Guided Connect]

  up --> scan
  yaml --> merge
  scan --> merge
  merge --> yaml
  merge --> cat
  cat --> api
  api --> ui
  ui -->|Scan again / Connect| api
  api -->|Rescan / Probe + Persist| merge
```

Trust boundaries:
- **Browser / Phone**: untrusted client behind Tailscale WhoIs + paired device cookie + same-origin middleware. Cannot write arbitrary files or inject inline secrets.
- **Local daemon (`roam up`)**: owns config directory (`0o700`), YAML files (`0o600`), local HTTP probes, and subprocess execution.
- **Local model servers (`localhost:11434`, `localhost:1234`, or user-specified HTTP/HTTPS URL)**: external HTTP endpoints probed with strict URL validation (`http`/`https`, no userinfo), bounded timeouts, and bounded response sizes (`1 MiB`).

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| CLI agent model handling | Universal `"default"` sentinel in `AgentSpec.Models` (UI label: `"Agent default"`) | Per-agent CLI scraping or hardcoded model catalogs | ACP and PTY adapters do not pass `ModelID` to subprocesses; a universal sentinel avoids brittle per-agent code and keeps dropdown validation intact |
| Local model discovery | Existing `internal/discovery` OpenAI `/v1/models` probes (Ollama + LM Studio) | Vendor-specific Ollama `/api/tags` or process inspection | OpenAI-compatible `/v1/models` works identically for Ollama, LM Studio, vLLM, and llama.cpp |
| Persistence | Atomic temp-file + `fsync`/rename writes to `agents.yaml` and `providers.yaml` validated via `config.LoadDir` | Keep discovered entries only in memory | User asked for YAML files to be created/updated automatically; atomic validated writes prevent corruption |
| Live reload | Mutex-guarded live catalog + `SessionEngine.SetProviders` | Require restarting `roam up` after adding a provider | Non-technical users on a phone should not have to SSH/walk back to their laptop to restart the daemon |
| Guided fallback UX | In-app "Scan again" + preset cards (Ollama, LM Studio, Custom URL) | Interactive terminal wizard during `roam up` | `roam up` often runs headlessly or before Ollama is started; phone-side one-tap setup is easier for non-technical users |

## 5. Data models

No new SQLite tables or migrations. On-disk YAML schemas remain `config.AgentsFile` (`agents.yaml`) and `config.ProvidersFile` (`providers.yaml`).

```mermaid
erDiagram
  AGENT_YAML {
    string id
    string protocol
    string command
    string[] models
  }
  PROVIDER_YAML {
    string id
    string base_url
    string api_key_env
    string[] models
    bool supports_audio
  }
  LIVE_CATALOG {
    AgentSpec[] agents
    ProviderSpec[] providers
    ForgeStatus[] forges
    Skill[] skills
  }
  AGENT_YAML ||--o{ LIVE_CATALOG : "merged into"
  PROVIDER_YAML ||--o{ LIVE_CATALOG : "merged into"
```

- **Merge rules**:
  - User-defined agents and providers always keep their custom fields (`args`, `env_allowlist`, `prompt_regex`, `api_key_env`, `keychain_key`, explicit `models`).
  - Newly discovered CLI agents get `models: ["default"]`.
  - Existing user agents that already specify `models` keep them; existing user agents with empty `models` and no same-id provider are left untouched unless explicitly configured, while discovered agents always carry `["default"]`.
  - Newly discovered local providers (`ollama`, `lmstudio`) are added with their probed `models`.
  - Existing local providers whose `id` and `base_url` match a live discovered local provider have their `models` refreshed when the live probe returns at least one model (if the server is currently stopped, previously saved `models` are preserved).
- **Caching / hot reads**: `GET /api/v1/capabilities` reads from the in-memory `LiveCatalog` under an `RWMutex` (sub-microsecond, no disk I/O per request).

## 6. API and event contracts

All endpoints below sit inside the existing authenticated `/api/v1` router (Tailscale WhoIs + paired device cookie + same-origin + idempotency middleware).

### `GET /api/v1/capabilities` (existing, now live-backed)
- **Response `200 OK`**: `{ agents: CapabilityAgent[], providers: CapabilityProvider[], skills: Skill[], forges: CapabilityForge[], workspace_roots: string[] }`
- Reads from the live catalog instead of static startup slices.

### `POST /api/v1/capabilities/rescan` (new)
- **Auth / Idempotency**: Paired device cookie + same-origin + `Idempotency-Key`.
- **Request**: `{}` (empty JSON object or empty body).
- **Behavior**: Re-runs discovery scan, merges with disk YAML, writes updated `agents.yaml` / `providers.yaml` atomically if changed, updates live catalog and `SessionEngine` providers.
- **Response `200 OK`**: Same shape as `GET /api/v1/capabilities`.
- **Errors**: RFC 9457 `application/problem+json` (`500 INTERNAL_ERROR` if disk write fails; unreachable local model servers are NOT errors—they simply aren't added).

### `POST /api/v1/providers` (new)
- **Auth / Idempotency**: Paired device cookie + same-origin + `Idempotency-Key`.
- **Request**: `{ id: string, base_url: string, api_key_env?: string, supports_audio?: boolean }`
- **Behavior**: Validates `id`, `base_url` (`http`/`https`, no userinfo), and `api_key_env` (valid env var name, never an inline secret); probes `<base_url>/models` to fetch live model IDs; upserts into `providers.yaml` atomically; updates live catalog and `SessionEngine` providers.
- **Response `200 OK`**: `{ provider: CapabilityProvider, capabilities: CapabilitiesResponse }`.
- **Errors**: RFC 9457 `application/problem+json`:
  - `400 BAD_REQUEST` (`VALIDATION_ERROR`): missing/invalid `id`, invalid `base_url`, invalid `api_key_env`, or inline secret detected.
  - `502 BAD_GATEWAY` (`PROVIDER_UNREACHABLE`): server did not respond, returned non-200, or returned zero models—with a plain-English `detail` telling the user what to check (e.g., "Could not reach http://localhost:11434/v1/models. Make sure Ollama is running and try again.").

## 7. Errors and resilience

- **Startup probe timeout**: `500ms` per local provider probe (Ollama + LM Studio run in parallel), so `roam up` never hangs when local servers are off.
- **Manual connect probe timeout**: `3s` on `POST /api/v1/providers` so slower or remote OpenAI-compatible endpoints succeed reliably, with response body capped at `1 MiB`.
- **YAML write safety**: Write to a temp file in `cfgDir` (`0o600`), validate via `config.LoadDir` on a staging check before rename, then atomically rename into place. If writing fails at startup, log a clear warning to `stderr` and still serve the in-memory discovered catalog rather than crashing `roam up`.
- **Offline local server preservation**: If Ollama was previously discovered and saved to `providers.yaml` and is temporarily stopped on a later `roam up`, keep the existing `providers.yaml` entry intact instead of deleting it.
- **User-facing messages**: Every UI error surfaces the plain-English RFC 9457 `detail` without raw Go stack traces or technical jargon.

## 8. Testing

- **Unit tests (Go)**:
  - `internal/discovery/scanner_test.go`: discovered CLI agents get `models: ["default"]`; `MergeBundle` refreshes models for matching local providers, preserves offline providers, and never clobbers user overrides.
  - `cmd/roam/up_discovery_test.go`: `roam up` on a fresh config dir auto-discovers a fake local `/v1/models` server and fake `PATH` agent, writes valid `agents.yaml` and `providers.yaml`, and prints the startup summary.
  - `internal/server/`: concurrent live catalog reload tests, `POST /api/v1/capabilities/rescan` contract tests, and `POST /api/v1/providers` validation + probe-failure + success tests.
  - `internal/session/`: `SetProviders` thread-safe reload test.
- **Unit tests (Web / Vitest)**:
  - `web/src/pages/NewSessionForm.test.tsx`: `"default"` renders as `"Agent default"`, and empty state renders the guided setup / Scan again card.
  - `web/src/components/ConnectProviderCard.test.tsx` (or `SessionsPanel` tests): preset buttons populate URLs, "Scan again" calls `POST /api/v1/capabilities/rescan`, "Connect" calls `POST /api/v1/providers`, errors render clearly, and capabilities update immediately.
- **E2E journey test (Go)**:
  - `cmd/roam/`: fresh config dir + fake local OpenAI server -> `roam up` creates `providers.yaml` -> paired client fetches `GET /api/v1/capabilities` -> starts a session -> connects a second fake provider via `POST /api/v1/providers` -> rescans via `POST /api/v1/capabilities/rescan`.
- **Not tested in v1**: real Ollama/LM Studio installation in CI (covered by `httptest.Server` fakes).

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Auto-discover, default CLI models, persist YAML, and wire catalog on roam up | — | `internal/discovery` default `"default"` model + local provider model refresh, atomic YAML persistence, and `cmd/roam/up.go` wiring + startup summary |
| task-002 | Support thread-safe live catalog and provider reload in server and engine | task-001 | `LiveCatalog` for `apiHandlers` and `SetProviders` on `SessionEngine` so changes apply without restarting `roam up` |
| task-003 | Add authenticated rescan and provider connect HTTP endpoints | task-002 | `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` with URL validation, live `/models` probe, YAML persistence, and plain-English problem+json errors |
| task-004 | Add one-tap scan and guided connect UI for non-technical users | task-003 | `"Agent default"` label, "Scan again" button, and preset-based Connect card (Ollama, LM Studio, Custom URL) in the web app |
| task-005 | Rebuild embedded PWA and add auto-discovery and connect E2E tests | task-003, task-004 | Rebuild `internal/webui/dist` and verify full fresh-start auto-discovery, YAML creation, rescan, connect, and session start |

## 10. Security and compliance

- **Authentication & origin**: Both new `POST` endpoints live under the authenticated `/api/v1` group requiring Tailscale WhoIs owner match, valid paired device cookie, matching Origin, and `Idempotency-Key`.
- **No inline secrets**: `POST /api/v1/providers` validates `api_key_env` using existing `config.validateProviders` rules (env var names only; rejects inline API keys or assignments).
- **Probe safety**: `POST /api/v1/providers` rejects non-`http`/`https` schemes and URLs containing userinfo, enforces a `3s` timeout, and caps response reads to `1 MiB`.
- **File permissions**: Config directory stays `0o700`; generated `agents.yaml` and `providers.yaml` stay `0o600`.
- **Out of scope**: Multi-user RBAC (Roam is single-owner per tailnet) and cloud OAuth flows.

## 11. Rollout and operations

- **Branching**: Implement on `merge/progress-till-now` (via issue branches per `split-plan` / `orchestrate-flow`). Do not merge to `main`.
- **Compatibility**: Existing `agents.yaml` and `providers.yaml` files remain 100% compatible; user overrides are never overwritten.
- **Observability**: `roam up` prints a concise startup summary of configured agents/providers (names and model counts only—no secrets or keys) and logs YAML persistence failures to `stderr`.
- **Rollback**: Reverting the commits restores static-only YAML loading without any database migration rollback.
