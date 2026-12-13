# Roam — Remove unused VCS MCP tools, read-only local VCS, and isolated `roam up` tests

## 1. Executive summary and problem statement

CI (`go test -race ./...`) fails on `master` in `internal/mcp` (`TestVCSTools_RealGitWorktree`) because `vcs.commit` invokes `git commit` without a global git author identity on clean runners. Root-cause inspection shows that Roam's `internal/mcp/vcs_tools.go` (`RegisterVCSTools`) and `internal/vcs` write/unused methods (`Commit`, `Push`, `Revert`, `ReadBlob`, `Status`) are dead code in production: Roam's architecture delegates external services and Git writes to the agents' own shell/MCP tools, while Roam only uses local read-only Git (`DiffStat`, `DiffFile`, `HeadSHA`, `CaptureSnapshot`) plus optional worktree isolation and writer leases. Separately, non-discovery `cmd/roam` tests (`up_test.go`, `up_lan_test.go`, `up_lan_cookie_test.go`, `startup_ux_test.go`, `pair_e2e_test.go`, `session_start_e2e_test.go`) inherit host `PATH` and localhost provider probes during `roam up`, causing `TestNoPairOmitsQRAndRejectsPair` (2s deadline) to time out whenever real CLI agents like `agy` or `grok` are installed. This plan removes the unused `vcs.*` MCP tools, trims `internal/vcs` to its read-only local surface, and isolates non-discovery `roam up` tests from host agents and providers.

Non-goals:

- Do not remove local read-only Git diffs (`DiffStat`, `DiffFile`), checkpoints/snapshots (`HeadSHA`, `CaptureSnapshot`), worktree isolation (`WorktreeManager`, `WriterLease`), or `init_git` project creation.
- Do not remove `internal/mcp` core (`registry.go`, `server.go`, `skill_tools.go`, `ui_tools.go`) or alter `internal/agent/openai_loop.go`.
- Do not weaken or alter `serveUp`'s synchronous 6s `syncStartupCatalog` contract or `cmd/roam/real_up_discovery_test.go`.
- Do not change SQLite schema, REST API shapes, WebSocket frames, `web/`, or `site/`.
- Do not merge to `main` or `master`; land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Delete unused `vcs.*` MCP tools (`vcs_tools.go`, `vcs_forge_tools.go`, `vcs_forge_tools_test.go`) and enforce no-VCS-MCP guard in `no_forge_test.go` | Yes | — | Removes dead code and eliminates the CI `git commit` author-identity failure at its root |
| Trim `internal/vcs` (`vcs.VCS`, `GitDriver`, `git_parse.go`, `git_test.go`, and `fakeGit` in `internal/server/handlers_test.go`) to read-only `DiffStat`, `DiffFile`, `HeadSHA` + snapshots/worktrees | Yes | — | Aligns `internal/vcs` with actual production usage and removes unused Git write/remote code paths |
| Isolate non-discovery `cmd/roam` `roam up` tests from host `PATH` agents and localhost Ollama/LM Studio probes | Yes | — | Makes `go test -race ./...` deterministic and fast on both clean CI runners and dev machines with installed CLI agents |
| Wire `skill_tools` / `ui_tools` into `cmd/roam` OpenAI loop | No | Later | Out of scope for this dead-code removal and CI reliability slice |
| Non-blocking background startup discovery UX for `roam up` | No | Later | Current startup contract requires catalog summary and `agents.yaml` ready before printing the pair URL |

## 3. System architecture

Production Roam keeps two distinct boundaries:

1. **Local workspace inspection & isolation (`internal/vcs`):** `cmd/roam/up.go` passes `vcs.NewGitDriver()` into `internal/server` (`ReadCache.DiffStat` and `handlers_projects.go` `DiffFile` for the Diff Drawer) and `vcs.NewWorktreeManager` into `internal/session` (`SessionEngine`, `CaptureSnapshot`, `WriterLease`). None of these mutate Git history or talk to remote repositories.
2. **Agent execution (`internal/agent`, `internal/mcp`):** External CLI agents (ACP/PTY) manage Git commits, branches, pushes, and remote forges through their own shell and MCP tools. `internal/mcp` retains its generic registry/server and `skill.*`/`ui.*` tools without owning `vcs.*` or `forge.*` tools.
3. **Test isolation boundary (`cmd/roam`):** Non-discovery `roam up` tests run `serveUp` against isolated `HOME`, an empty `PATH` directory, and stubbed localhost HTTP probes (`localhost:11434`, `localhost:1234`), while `real_up_discovery_test.go` and `up_discovery_test.go` continue to verify real host ACP probes and stubbed discovery respectively.

```mermaid
flowchart LR
  up["cmd/roam/up.go"] --> server["internal/server (DiffStat, DiffFile)"]
  up --> session["internal/session (Worktrees, Snapshots)"]
  server --> vcs["internal/vcs (read-only Git + Worktrees)"]
  session --> vcs
  agent["External CLI Agents (ACP/PTY)"] --> agentMcp["Agent's own Git / MCP tools"]
  mcp["internal/mcp (Registry, Server, Skill, UI)"] -. "no vcs.* / no forge.*" .-> vcs
```

Trust boundary: Roam never executes `git commit`, `git push`, or `git checkout HEAD --` on user repositories and never touches remote Git credentials; `internal/vcs` stays restricted to bounded local read commands (`rev-parse`, `diff`, `ls-files`) and Roam-managed worktree paths under `.roam/worktrees`.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| MCP VCS tools | Delete `vcs_tools.go`, `vcs_forge_tools.go`, `vcs_forge_tools_test.go` | Patch `setupTempGitRepoWithRemote` with `git config user.name/email` and keep unused tools | Patching a test for unwired dead code preserves unused attack surface and contradicts Roam's agent-owned MCP design |
| `internal/vcs` interface | Narrow `vcs.VCS` and `GitDriver` to `DiffStat`, `DiffFile`, `HeadSHA` (plus `CaptureSnapshot`, `WorktreeManager`, `WriterLease`) | Keep `Commit`/`Push`/`Revert`/`ReadBlob`/`Status` for hypothetical future callers | Narrowing removes dead code, drops unused remote-timeout and porcelain-status parsers, and guarantees Roam cannot accidentally write Git history |
| `cmd/roam` test isolation | Isolate `PATH` and localhost Ollama/LM Studio probes in non-discovery `roam up` test helper | Raise `up_test.go` timeouts from 2s to 10s | Raising timeouts would still spawn real host `agy`/`grok` processes during flag/cookie tests, keeping runs slow and host-dependent |

## 5. Data models

No SQLite tables, columns, migrations, indexes, or caches change. Existing `roam.db` files and `checkpoints.git_head_sha` / `diff_patch` columns remain untouched and backward-compatible.

```mermaid
erDiagram
  PROJECT {
    string id PK
    string path
    string vcs_type
  }
  CHECKPOINT {
    string id PK
    string session_id FK
    string git_head_sha
    string diff_patch
  }
  PROJECT ||--o{ CHECKPOINT : "snapshots via HeadSHA and diff"
```

## 6. API and event contracts

No HTTP endpoints, query parameters, WebSocket frames, or CLI flags change.

- `GET /api/v1/projects/{id}/diff` continues to return `DiffStat` (via `ReadCache`) and `DiffFile` (via `vcs.VCS`) with RFC 9457 `application/problem+json` on errors.
- `POST /api/v1/sessions` and `POST /api/v1/sessions/{id}/stop` continue to use `WorktreeManager`, `WriterLease`, and `CaptureSnapshot`.
- `internal/mcp` no longer exports `RegisterVCSTools`, `VCSToolsConfig`, `ReadBlobOutput`, `CommitOutput`, `PushOutput`, or `RevertOutput`.

## 7. Errors and resilience

- `internal/vcs` read operations keep their existing bounded execution (`defaultLocalTimeout = 15s`, `defaultMaxOutputBytes = 2 MiB`, `GIT_TERMINAL_PROMPT=0`, `--` path separator against flag injection) and respect `context.Canceled` / `context.DeadlineExceeded`.
- Removing `Commit`, `Push`, and `Revert` removes the `Author identity unknown` (`exit status 128`) and remote-push failure modes from Roam entirely.
- Isolating `cmd/roam` non-discovery tests prevents host CLI binaries or local Ollama/LM Studio stalls from consuming the 2s–8s test deadlines, while `serveUp`'s runtime `startupDiscoveryTimeout` (6s) and `startupDiscoveryACPProbeTimeout` (5s) remain unchanged.

## 8. Testing

Pyramid: compile-time guards and unit tests in `internal/mcp` and `internal/vcs`; HTTP handler and cache tests in `internal/server`; session worktree/checkpoint tests in `internal/session`; isolated `roam up` process tests plus real host ACP discovery tests in `cmd/roam`. Browser UI e2e is not modified because neither `web/` nor `site/` changes.

- **Shipped behavior:** `internal/mcp` contains no `vcs.*` or `forge.*` MCP tools and does not import `internal/vcs`.
  - **Surface:** `internal/mcp` package and repo import graph.
  - **Command:** `env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" go test -race -count=1 ./internal/mcp`
  - **Evidence:** Exit 0; `no_forge_test.go` passes asserting `vcs_tools.go`, `vcs_forge_tools.go`, `forge_tools.go`, and `internal/forge` are absent and `internal/mcp` does not import `internal/vcs`.
  - **Connected features:** `internal/agent/openai_loop.go` (`go test -race -count=1 ./internal/agent`), `internal/mcp` skill & UI tools (`TestRegisterSkillTools_*`, `TestRegisterUITools_*` in the command above).

- **Shipped behavior:** `internal/vcs` exposes only read-only local Git (`DiffStat`, `DiffFile`, `HeadSHA`), `CaptureSnapshot`, `WorktreeManager`, and `WriterLease`, with all unused write/status/blob methods removed.
  - **Surface:** `internal/vcs`, `internal/server`, `internal/session`.
  - **Command:** `go vet ./... && go test -race -count=1 ./internal/vcs ./internal/server ./internal/session`
  - **Evidence:** Exit 0; `TestGitDriverDiffStatAndDiffFile` (plus truncation, dash-prefixed path safety, context cancellation), `TestCaptureSnapshot*`, `TestWorktreeManager*`, and server diff-cache / diff-problem tests all pass.
  - **Connected features:** Project Diff Drawer API (`internal/server/handlers_projects.go`, `internal/server/cache.go`, `internal/server/project_diff_problem_test.go`), session checkpoints and worktrees (`internal/session/checkpoint_test.go`, `internal/session/non_git_session_test.go`, `internal/session/engine_test.go`), `cmd/roam/up.go` (`go build ./cmd/roam`).

- **Shipped behavior:** Non-discovery `cmd/roam` `roam up` tests are isolated from host `PATH` agents and localhost Ollama/LM Studio probes, passing reliably under both developer `PATH` (with `agy`/`grok` installed) and clean CI `PATH`.
  - **Surface:** `cmd/roam` test suite.
  - **Command:** `go test -race -count=1 ./cmd/roam` (with normal host `PATH`) AND full CI clean-env sweep `env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" go test -race -count=1 ./...`
  - **Evidence:** Exit 0 on both runs; `TestNoPairOmitsQRAndRejectsPair`, `TestUpLANPrintsPairURLAndReturnsOnCancel`, `TestUpLANBindLANPrintsLaptopAndPhoneURLs`, `TestUpLANBindLANServesPhoneAndRejectsForeignOrigin`, `TestPairE2EEmbeddedPWAAndCookieJar`, and `TestPhoneSessionWorkspaceE2E` pass cleanly without spawning host agents.
  - **Connected features:** Real host ACP discovery (`cmd/roam/real_up_discovery_test.go`: `TestRealUpDiscoversInstalledACPAgentModels`, `TestRealUpHealsStaleAgentsYAMLWithEmptyArgsAndModels`, `TestRealUpStartupAndRescanScanBudgetSupportsACPProbes`) and stubbed discovery (`cmd/roam/up_discovery_test.go`, `cmd/roam/auto_discovery_e2e_test.go`, `cmd/roam/up_rescan_connect_test.go`) continue to pass unchanged.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Remove unused VCS MCP tools and update no-forge guard | — | Delete `internal/mcp/vcs_tools.go`, `vcs_forge_tools.go`, `vcs_forge_tools_test.go`; update `internal/mcp/no_forge_test.go` to forbid `vcs.*` MCP tools and `internal/vcs` imports from `internal/mcp` |
| task-002 | Trim `internal/vcs` to read-only local Git, snapshots, and worktrees | task-001 | Remove unused `Commit`, `Push`, `Revert`, `ReadBlob`, `Status` and dead helpers/types from `internal/vcs` and `fakeGit` in `internal/server/handlers_test.go`; update `internal/vcs/git_test.go` |
| task-003 | Isolate non-discovery `cmd/roam` `roam up` tests from host discovery | — | Isolate `PATH` and localhost Ollama/LM Studio HTTP probes in non-discovery `roam up` tests so `go test -race ./...` passes deterministically with or without host CLI agents; keep `real_up_discovery_test.go` intact |

## 10. Security and compliance

In scope:

- Eliminating `vcs.commit`, `vcs.push`, `vcs.revert`, and `GitDriver.Commit`/`Push`/`Revert` shrinks Roam's attack surface so Roam cannot mutate Git history or invoke remote `git push`.
- Existing `--` path separator enforcement in `DiffFile`, `validateRepoDir`, `validatePath`, `validateRef`, `validateSessionID`, and `os.OpenRoot` in `CaptureSnapshot` stay intact and tested.

Out of scope: Tailscale auth, device pairing cookies, agent-side MCP sandboxing, and GitHub Actions runner credentials.

## 11. Rollout and operations

No database migration, config change, or feature flag. Land issues on `merge/progress-till-now`, then fast-forward/merge to `master` once verified.

Verification before merge:

```bash
go vet ./...
go test -race -count=1 ./...
env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
  PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" \
  GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" \
  go test -race -count=1 ./...
```

Rollback is reverting the issue commits on `merge/progress-till-now`.
