# Core Go packages: store, config, vcs, and forge

The Layer 2 internal Go packages provide pure-Go SQLite persistence with WAL/migrations/backups (`internal/store`), strict YAML configuration loading and `~/.roam/` bootstrap (`internal/config`), safe Git command execution with `--` path sanitization and bounded output (`internal/vcs`), and multi-forge PR/check/remote-URL support (`internal/forge`).

## Sub-features

- `store-sqlite` opens file-backed and in-memory SQLite databases via `modernc.org/sqlite`, applies WAL/foreign-key/timeout pragmas, migrates the 10-table/6-index schema idempotently, and writes `<path>.bak.<version>` before pending migrations on existing file-backed databases.
- `config-yaml` bootstraps `~/.roam/` idempotently (`0700`), loads `config.yaml`, `agents.yaml`, and `providers.yaml` with strict `KnownFields(true)` decoding, and validates agent protocols/regexes and provider `http`/`https` base URLs.
- `vcs-git` executes `git` operations (`Status`, `DiffStat`, `DiffFile`, `ReadBlob`, `Commit`, `Push`, `Revert`, `HeadSHA`) with `GIT_TERMINAL_PROMPT=0`, `--` path sanitization against dash-prefixed flag injection, context timeouts, and lazy diff/blob truncation.
- `forge-goscm` parses `http`/`https`/`ssh`/`git`/SCP remote URLs into forge types (`github`, `gitlab`, `bitbucket`, `gitea`, `forgejo`), runs all six `Forge` methods against upstream APIs, and normalizes HTTP errors (`401`/`403`/`404`/`429`).

## How to get to it (user POV)

- Run `go test -v -count=1 -race ./internal/store/... ./internal/config ./internal/vcs ./internal/forge` from the repository root.
- Run `make test`, `make test-race`, and `make vet` to exercise all four packages alongside `cmd/roam` and `internal/logging`.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- Go is installed on `PATH` or at `/home/ash/.local/go/bin/go`, and `git` is installed on `PATH`.
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK` (after `launch`).

- **SQLite store suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/store-race.txt" -- -v -count=1 -race ./internal/store/...`. Exit code is `0` and all four tests (`TestOpenFileBackedDBAppliesPragmasAndSchema`, `TestOpenInMemoryDBAppliesPragmasAndSchema`, `TestOpenReRunIsIdempotentWithoutDuplicateBackups`, `TestOpenExistingDBBacksUpBeforePendingMigration`) report `--- PASS`.
- **YAML config suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/config-race.txt" -- -v -count=1 -race ./internal/config`. Exit code is `0` and all four tests (`TestLoadDirValidConfigs`, `TestLoadDirValidationErrors`, `TestLoadDirMissingDirAndPartialFiles`, `TestDefaultDirAndBootstrap`) report `--- PASS`.
- **Git VCS suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/vcs-race.txt" -- -v -count=1 -race ./internal/vcs`. Exit code is `0` and all five tests (`TestGitDriverStatusDiffAndReadBlob`, `TestGitDriverDiffFileAndReadBlobTruncation`, `TestGitDriverCommitRevertAndPush`, `TestGitDriverDashPrefixedPathsCannotInjectFlags`, `TestGitDriverRespectsContextCancellationAndTimeout`) report `--- PASS`.
- **Forge Go-SCM suite.** Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/core-packages/forge-race.txt" -- -v -count=1 -race ./internal/forge`. Exit code is `0` and all four tests (`TestParseRemoteURL`, `TestGoSCMDriverSixForgeMethods`, `TestGoSCMDriverNormalizesUpstreamHTTPErrors`, `TestGoSCMDriverSupportsAllForgesAndTimeout`) report `--- PASS`.

## Gotchas

- These four packages are internal Go packages not yet wired into `cmd/roam` CLI subcommands; drive them through `control-roam.sh gotest` (which isolates `HOME`, `XDG_CONFIG_HOME`, and `TMPDIR` inside `$ROAM_VERIFY_SCRATCH`) until daemon commands expose them.
- `internal/vcs` tests shell out to the real `git` binary in temporary repositories; ensure `git` is on `PATH`.
- `internal/forge` tests use local `httptest.NewServer` mocks and require no external network access.
- `internal/store` uses pure-Go `modernc.org/sqlite` (compiles under `CGO_ENABLED=0`), while `-race` requires CGO support on the host toolchain.
