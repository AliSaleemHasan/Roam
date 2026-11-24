# Core Go packages: store, config, vcs, and forge

The internal Go packages provide pure-Go SQLite persistence with WAL/migrations/backups, owner lock, project/session CRUD + keyset pagination, and atomic pairing/device auth (`internal/store`); strict YAML configuration loading, `~/.roam/` bootstrap, secret vault resolution, symlink-safe workspace path validation, and inline plaintext secret rejection (`internal/config`); safe Git command execution with `--` path sanitization, bounded output, parallel worktree management, and single-writer leases (`internal/vcs`); and multi-forge PR/check/remote-URL support across both zero-token CLI drivers (`gh`/`glab`/`tea`), `go-scm` API fallback, and `ForgeResolver` (`internal/forge`).

## Sub-features

- `store-sqlite` opens file-backed and in-memory SQLite databases via `modernc.org/sqlite`, applies WAL/foreign-key/timeout pragmas, migrates the 10-table/6-index schema idempotently, and writes `<path>.bak.<version>` before pending migrations on existing file-backed databases.
- `store-crud-auth` enforces the set-once owner lock (`owner.go`), project CRUD with path relocation preserving sessions and keyset pagination (`projects.go`), session CRUD with filtering and keyset pagination (`sessions.go`), and atomic single-use pairing token consumption plus device lifecycle/revocation/expiry (`auth.go`).
- `config-yaml` bootstraps `~/.roam/` idempotently (`0700`), loads `config.yaml`, `agents.yaml`, and `providers.yaml` with strict `KnownFields(true)` decoding, and validates agent protocols/regexes and provider `http`/`https` base URLs.
- `config-security` resolves secrets from `env:` and `keychain:` references via `SecretVault` (`secrets.go`), validates workspace paths against symlink escapes, dangling symlinks, and directory traversal via `ValidateWorkspacePath` (`paths.go`), and rejects inline plaintext secrets in `LoadDir` (`loader.go`).
- `vcs-git` executes `git` operations (`Status`, `DiffStat`, `DiffFile`, `ReadBlob`, `Commit`, `Push`, `Revert`, `HeadSHA`) with `GIT_TERMINAL_PROMPT=0`, `--` path sanitization against dash-prefixed flag injection, context timeouts, and lazy diff/blob truncation.
- `vcs-worktree-lease` isolates parallel agent sessions in dedicated Git worktrees on dirty repos with cleanup/pruning and unsafe session-ID/ref rejection (`worktree.go`), and enforces single-writer canonical-path concurrency leases (`lease.go`).
- `forge-goscm` parses `http`/`https`/`ssh`/`git`/SCP remote URLs into forge types (`github`, `gitlab`, `bitbucket`, `gitea`, `forgejo`), runs all six `Forge` methods against upstream APIs, and normalizes HTTP errors (`401`/`403`/`404`/`429`).
- `forge-cli-resolver` drives zero-token `gh`, `glab`, and `tea` CLI dialects with normalized outputs, sanitized errors, and timeouts (`cli_driver.go`, `cli_errors.go`, `cli_dialect_{gh,glab,tea}.go`), and resolves authenticated CLI drivers first before falling back to `go-scm` (`resolver.go`).

## How to get to it (user POV)

- Run `go test -v -count=1 -race ./internal/store/... ./internal/config ./internal/vcs ./internal/forge` from the repository root.
- Run `make test`, `make test-race`, and `make vet` to exercise all four packages alongside `cmd/roam` and `internal/logging`.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- Go is installed on `PATH` or at `/home/ash/.local/go/bin/go`, and `git` is installed on `PATH`.
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK` (after `launch`).

- **SQLite store, CRUD & auth suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/store-race.txt" -- -v -count=1 -race ./internal/store/...`. Exit code is `0` and all ten tests (`TestOpenFileBackedDBAppliesPragmasAndSchema`, `TestOpenInMemoryDBAppliesPragmasAndSchema`, `TestOpenReRunIsIdempotentWithoutDuplicateBackups`, `TestOpenExistingDBBacksUpBeforePendingMigration`, `TestOwnerLockSetOnce`, `TestProjectCRUDAndPathRelocationPreservesSessions`, `TestListProjectsKeysetPagination`, `TestSessionCRUDFilterAndKeysetPagination`, `TestPairingTokenAtomicConcurrentConsumeAndExpiry`, `TestDeviceLifecycleRevocationAndExpiry`) report `--- PASS`.
- **YAML config & security suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/config-race.txt" -- -v -count=1 -race ./internal/config`. Exit code is `0` and all eight tests (`TestLoadDirValidConfigs`, `TestLoadDirValidationErrors`, `TestLoadDirMissingDirAndPartialFiles`, `TestDefaultDirAndBootstrap`, `TestSecretVaultResolveAndActiveSecrets`, `TestValidateWorkspacePathAllowed`, `TestValidateWorkspacePathRejected`, `TestLoadDirRejectsInlinePlaintextSecrets`) report `--- PASS`.
- **Git VCS, worktrees & writer-lease suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/vcs-race.txt" -- -v -count=1 -race ./internal/vcs`. Exit code is `0` and all nine tests (`TestGitDriverStatusDiffAndReadBlob`, `TestGitDriverDiffFileAndReadBlobTruncation`, `TestGitDriverCommitRevertAndPush`, `TestGitDriverDashPrefixedPathsCannotInjectFlags`, `TestGitDriverRespectsContextCancellationAndTimeout`, `TestWorktreeManagerParallelIsolationOnDirtyRepo`, `TestWorktreeManagerRemoveAndPruneStale`, `TestWorktreeManagerRejectsUnsafeSessionIDAndRef`, `TestWriterLeaseCanonicalPathAndConcurrency`) report `--- PASS`.
- **Forge Go-SCM, CLI drivers & resolver suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/forge-race.txt" -- -v -count=1 -race ./internal/forge`. Exit code is `0` and all nine tests (`TestParseRemoteURL`, `TestGoSCMDriverSixForgeMethods`, `TestGoSCMDriverNormalizesUpstreamHTTPErrors`, `TestGoSCMDriverSupportsAllForgesAndTimeout`, `TestCLIDriverGitHubNormalizedOutputs`, `TestCLIDriverGitLabNormalizedOutputs`, `TestCLIDriverTeaNormalizedOutputs`, `TestCLIDriverSanitizesErrorsAndEnforcesTimeout`, `TestForgeResolverPrefersAuthenticatedCLIAndFallsBackToGoSCM`) report `--- PASS`.

## Gotchas

- These four packages are internal Go packages not yet wired into `cmd/roam` CLI subcommands; drive them through `control-roam.sh gotest` (which isolates `HOME`, `XDG_CONFIG_HOME`, and `TMPDIR` inside `$ROAM_VERIFY_SCRATCH`) until daemon commands expose them.
- `internal/vcs` tests shell out to the real `git` binary in temporary repositories (including `git worktree`); ensure `git` is on `PATH`.
- `internal/forge` tests use local `httptest.NewServer` mocks and fake CLI stubs; they require no external network access or host `gh`/`glab`/`tea` logins.
- `internal/store` uses pure-Go `modernc.org/sqlite` (compiles under `CGO_ENABLED=0`), while `-race` requires CGO support on the host toolchain.
