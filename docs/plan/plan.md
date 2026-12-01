# Remove unused forge code and lean out Roam — implementation plan

## 1. Executive summary and problem statement

Roam's core value is a fast, voice-first phone-to-laptop bridge over Tailscale that lets you talk to and steer local coding agents and models. Because modern agents and models already connect to GitHub, GitLab, Slack, Telegram, and other external services through MCP, maintaining custom Forge drivers (`internal/forge`, `github.com/drone/go-scm`, `gh`/`glab`/`tea` CLI probes, and `forge.*` MCP tools) adds dead code, extra dependencies, and unnecessary complexity—none of `internal/forge` is even wired into `cmd/roam`. This plan cleanly removes all unused Forge code, probes, API fields, and stale site copy while preserving local `git` diff/worktree support and full backward compatibility with existing `roam.db` files.

- Do not remove local `internal/vcs/` (`git` diff drawer and optional worktree isolation).
- Do not drop or alter existing columns in `internal/store/migrations/0001_init.sql` so existing `roam.db` databases keep opening cleanly.
- Do not remove `internal/mcp/` itself—only the unused `forge_tools.go` bindings; keep the local MCP registry used by `internal/agent/openai_loop.go`.
- Do not add custom Slack, Telegram, or remote Git API integrations.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Delete `internal/forge/` and remove `github.com/drone/go-scm` from `go.mod` | yes | — | Completely unused by `cmd/roam`; heavy third-party dependency |
| Remove `internal/mcp/forge_tools.go` and forge MCP tests | yes | — | External forge operations belong to user MCP servers |
| Remove `probeForge`, `ForgeStatus`, and `gh`/`glab`/`tea` scanning from `internal/discovery/` | yes | — | Eliminates unnecessary subprocess probes on every scan |
| Remove `forges` from `GET /api/v1/capabilities` and `forge_type`/`forge_remote` from HTTP/TS types | yes | — | Simplifies API contract and frontend types |
| Update `site/` copy and tests from "any forge" to voice-first, MCP-first positioning | yes | — | Keeps public site aligned with updated `mvp.md` |
| Dedicated hands-free voice command mode & local Whisper STT | no | yes | Tracked as v0.2 in `mvp.md` after core cleanup lands |

## 3. System architecture

Removing the Forge layer leaves a clean, focused runtime topology: the phone/browser talks over Tailscale to the Go daemon, which bridges directly to local agents (ACP/PTY) and OpenAI-compatible model servers, plus optional local `git` diffs and SQLite session state. All external integrations (GitHub, GitLab, Slack, Telegram, etc.) live outside Roam as MCP servers attached to the agents/models.

```mermaid
flowchart LR
  phone[Phone PWA: Voice + Text]
  daemon[Roam Daemon: Auth + Sessions + Capabilities]
  agents[Local Agents: ACP / PTY / OpenAI]
  vcs[Local Git: Diff + Optional Worktree]
  mcp[External MCP Servers: GitHub / GitLab / Slack / etc.]

  phone -->|Tailscale HTTPS + WS| daemon
  daemon --> agents
  daemon --> vcs
  agents -->|MCP| mcp
```

Trust boundaries remain unchanged: browser/phone is untrusted behind Tailscale `WhoIs` + paired device cookie + same-origin checks; the daemon runs locally on the user's machine; external APIs are never called directly by Roam for Git forges.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| External integrations | Rely on agent/model MCP servers | Keep `internal/forge` + `drone/go-scm` + CLI dialects | Zero custom maintenance; works for GitHub, GitLab, Slack, Telegram, and any future service automatically |
| Local VCS | Keep `internal/vcs` (local `git` CLI) | Delete `internal/vcs` too | Phone diff viewer and optional worktree isolation are local-only and already lightweight |
| SQLite schema | Leave `0001_init.sql` columns untouched; stop exposing `forge_*` in API/UI | Write a destructive `ALTER TABLE DROP COLUMN` migration | Avoids risky SQLite table-rebuild migrations while keeping existing `roam.db` files 100% compatible |

## 5. Data models

No database schema migration is required. `projects` rows in `0001_init.sql` keep their existing default-empty `forge_type` and `forge_remote` columns on disk for backward compatibility, while `store.Project`, `projectJSON`, `CapabilityResponse`, and `web/src/types/workspace.ts` stop exposing forge fields.

```mermaid
erDiagram
  PROJECT {
    string id
    string name
    string path
    string vcs_type
  }
  CAPABILITIES {
    Agent[] agents
    Provider[] providers
    Skill[] skills
    string[] workspace_roots
  }
```

No new indexes, pagination changes, or cache changes.

## 6. API and event contracts

### `GET /api/v1/capabilities` (simplified)
- **Response `200 OK`**: `{ agents: CapabilityAgent[], providers: CapabilityProvider[], skills: Skill[], workspace_roots: string[] }`
- Removes the unused `forges` key.

### `GET /api/v1/projects` and `POST /api/v1/projects` (simplified)
- **Project JSON**: `{ id, name, path, root_id?, vcs_type?, updated_at? }`
- Omits `forge_type` and `forge_remote`.
- Auth, idempotency, and RFC 9457 error responses remain unchanged.

## 7. Errors and resilience

- Eliminating `probeForge` removes three external CLI subprocess checks (`gh auth status`, `glab auth status`, `tea login list`) from every discovery scan, reducing startup latency and eliminating subprocess timeout noise.
- Existing `roam.db` files continue to open and read projects cleanly without migration errors.

## 8. Testing

- **Go unit & contract tests**:
  - `go test -race ./...` and `go vet ./...` verifying zero remaining imports of `internal/forge` or `github.com/drone/go-scm`.
  - Updated `internal/discovery/scanner_test.go`, `internal/discovery/cache_test.go`, `internal/mcp/vcs_forge_tools_test.go` (renamed/trimmed to VCS tools), `internal/server/handlers_test.go`, and `internal/server/capabilities_roots_test.go`.
- **Frontend tests**:
  - `npm --prefix web test` and `npm --prefix web run build` verifying updated `ProjectRecord` and `CapabilitiesResponse` parsers.
- **Public site tests**:
  - `npm --prefix site test` (or `node --test site/tests/site.test.mjs`) verifying updated voice-first / MCP-first copy.
- **Embedded PWA build**:
  - `make build-pwa` and `go test -tags embedweb ./cmd/roam/...`.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Remove internal/forge, MCP forge tools, and drone/go-scm dependency | — | Delete `internal/forge/`, `internal/mcp/forge_tools.go`, trim MCP tests, and tidy `go.mod`/`go.sum` |
| task-002 | Remove forge probing and forge fields from discovery and server | task-001 | Clean `internal/discovery/` and `internal/server/` capabilities/projects payloads and tests |
| task-003 | Remove stale forge fields and copy from web/ and site/ | task-002 | Clean `web/src/types/workspace.ts`, `web/src/api/client.ts`, `site/index.html`, and tests |
| task-004 | Rebuild embedded PWA and run full verification suite | task-003 | Run `make build-pwa`, `go vet`, `go test -race ./...`, web tests, and site tests |

## 10. Security and compliance

- Deleting `internal/forge` and `github.com/drone/go-scm` reduces supply-chain attack surface and removes subprocess execution of `gh`/`glab`/`tea` during discovery.
- Auth, Tailscale `WhoIs`, pairing, origin checks, and secret isolation remain completely unchanged.

## 11. Rollout and operations

- **Branching**: Land on `merge/progress-till-now` via sequential issue branches (`issue-071`–`issue-074`) stacked after `issue-065`–`issue-070`. Do not merge to `main`.
- **Compatibility**: Existing `roam.db` and YAML configs remain backward-compatible.
- **Rollback**: Standard git revert restores deleted files if ever needed.
