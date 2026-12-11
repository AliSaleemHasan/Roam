---
id: issue-131
title: Add black-box roam-runner E2E tests and batch-apply consumer guide
parent: null
branch: issue/issue-131
deps: [issue-129]
source_tasks: [task-004]
domain: test
---

# issue-131: Add black-box roam-runner E2E tests and batch-apply consumer guide

## Intent

Lock the external CLI/JSON contract of the compiled `roam-runner` binary with black-box E2E tests against local fake OpenAI-compatible and stub ACP servers, and document the exact installation and Python subprocess integration for `batch-apply`.

## Inputs

- Compiled `cmd/roam-runner` CLI from `issue-129`.
- `docs/plan/plan.md` §6 (JSON/NDJSON contract and exit codes).

## Outputs

- `cmd/roam-runner/e2e_test.go` compiling a real temporary `roam-runner` binary and executing end-to-end assertions for `discover --json`, `run --json`, `run --stream` (NDJSON), `--prompt-file` and `stdin`, unknown agent (exit `2`), timeout (exit `124`), and clean JSON-only stdout.
- `docs/roam-runner.md` documenting install options (`go install` / GitHub Release binary), CLI flags, exit codes, JSON/NDJSON schemas (`schema_version: "1"`), and a copy-paste Python `subprocess.run` adapter snippet for `batch-apply`.

## Sub-tasks

1. Write black-box binary tests in `cmd/roam-runner/e2e_test.go` using local `httptest` OpenAI-compatible mock and a tiny stub ACP executable to verify `discover`, `run`, `--stream`, stdin/file prompts, timeout exit `124`, and unknown agent exit `2`.
2. Write `docs/roam-runner.md` documenting the stable `schema_version: "1"` JSON/NDJSON contract, exit codes, permission modes, and a concise Python subprocess example for `batch-apply`.
3. Run the full Go test suite with `-race` to verify zero flakes or regressions.

## Acceptance criteria

- [ ] `cmd/roam-runner/e2e_test.go` compiles and executes the real `roam-runner` binary across `discover --json`, `run --json`, `run --stream`, stdin/file prompt, exit `2`, and exit `124` cases with zero flaky external network calls. Evidence: `go test -race -v ./cmd/roam-runner/...`.
- [ ] Every E2E case asserts `stdout` parses as strict JSON or NDJSON with no interleaved log lines. Evidence: `go test -race ./cmd/roam-runner/...`.
- [ ] `docs/roam-runner.md` accurately matches the implemented flags, exit codes, and JSON fields and includes a working Python `batch-apply` subprocess example. Evidence: file review against `cmd/roam-runner/cli.go`.
- [ ] Full repo Go tests remain green. Evidence: `go test -race ./cmd/roam-runner/... ./internal/runner/... ./cmd/roam/...`.

## Test strategy

Run `go test -race -v ./cmd/roam-runner/...` and `go test -race ./internal/runner/... ./cmd/roam/...`.
