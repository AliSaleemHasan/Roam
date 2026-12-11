---
id: issue-129
title: Implement cmd/roam-runner standalone CLI with JSON and NDJSON contracts
parent: null
branch: issue/issue-129
deps: [issue-128]
source_tasks: [task-002]
domain: api
---

# issue-129: Implement cmd/roam-runner standalone CLI with JSON and NDJSON contracts

## Intent

Ship a thin, standalone CLI binary (`cmd/roam-runner`) exposing `discover`, `run`, and `--version` with strict `stdout` JSON / `stderr` diagnostics separation and deterministic exit codes (`0`, `1`, `2`, `124`) so external orchestrators like `batch-apply` can invoke it as a subprocess.

## Inputs

- `internal/runner` (`Discover`, `Run`, `DiscoverResponse`, `RunResponse`, `PermissionMode`) from `issue-128`.
- `cmd/roam/cli.go` (for consistent flag/version conventions).

## Outputs

- `cmd/roam-runner/main.go` and `cmd/roam-runner/cli.go` implementing:
  - `roam-runner discover [--config-dir <dir>] [--timeout 6s] [--json]`
  - `roam-runner run --agent <id> [--model <id>] [--workdir <dir>] [--prompt <text> | --prompt-file <path>] [--timeout 10m] [--permission-mode deny|allow] [--stream] [--json]` (also reads prompt from `stdin` when neither `--prompt` nor `--prompt-file` is passed)
  - `roam-runner --version`
  - Exit codes: `0` success, `1` agent/runtime failure (JSON error payload on stdout), `2` invalid flags or unknown agent/model, `124` timeout.
  - Signal handling (`SIGINT`/`SIGTERM`) cancelling execution cleanly.
- `cmd/roam-runner/cli_test.go` covering flag parsing, stdin/prompt-file inputs, JSON/NDJSON output, exit codes, and a dependency-isolation test asserting `go list -deps ./cmd/roam-runner` excludes `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, and `internal/webui`.

## Sub-tasks

1. Implement `cmd/roam-runner/main.go` and `cmd/roam-runner/cli.go` wiring `discover`, `run`, `--version`, signal cancellation, strict stdout JSON/NDJSON, stderr-only logs, and exit codes `0/1/2/124`.
2. Add unit tests in `cmd/roam-runner/cli_test.go` for CLI argument validation, prompt sources (flag/file/stdin), `--stream` NDJSON framing, and exit code mapping.
3. Add a dependency-isolation test in `cmd/roam-runner/cli_test.go` verifying `./cmd/roam-runner` has zero dependency on Tailscale, SQLite, server, transport, or webui packages.

## Acceptance criteria

- [ ] `roam-runner discover --json` and `roam-runner run --json` / `--stream` emit strictly valid JSON/NDJSON on `stdout` with all diagnostics written only to `stderr`. Evidence: `go test -race ./cmd/roam-runner/...`.
- [ ] Exit codes match the contract (`0` success, `1` runtime/agent error, `2` invalid args or unknown agent/model, `124` timeout) across flag, file, and stdin prompt inputs. Evidence: `go test -race ./cmd/roam-runner/...`.
- [ ] Dependency isolation test proves `go list -deps ./cmd/roam-runner` does not include `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui`. Evidence: `go test -race ./cmd/roam-runner/...`.
- [ ] Existing `cmd/roam` CLI builds and passes tests untouched. Evidence: `go test -race ./cmd/roam/... && go build -o bin/roam ./cmd/roam && go build -o bin/roam-runner ./cmd/roam-runner`.

## Test strategy

Run `go test -race ./cmd/roam-runner/... ./internal/runner/... ./cmd/roam/...` and `CGO_ENABLED=0 go build -o bin/roam-runner ./cmd/roam-runner`.
