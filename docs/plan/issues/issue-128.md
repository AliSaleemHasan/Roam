---
id: issue-128
title: Create internal/runner facade for headless discovery and execution
parent: null
branch: issue/issue-128
deps: []
source_tasks: [task-001]
domain: api
---

# issue-128: Create internal/runner facade for headless discovery and execution

## Intent

Create a small, headless Go facade (`internal/runner`) that wraps `internal/discovery`, `internal/agent`, and optional `internal/config` so external tools (such as Python `batch-apply`) can discover local agents/models and run single-turn prompts without pulling in Tailscale (`tsnet`), SQLite, HTTP server, or web UI dependencies.

## Inputs

- `internal/discovery/scanner.go`, `internal/discovery/merge.go`, `internal/discovery/probes.go`, `internal/discovery/acp_probe.go`.
- `internal/agent/provider.go`, `internal/agent/acp.go`, `internal/agent/openai_provider.go`.
- `internal/config/loader.go`, `internal/config/types.go`.
- `cmd/roam/up_discovery.go` (default discovery timeouts).

## Outputs

- `internal/runner/types.go` defining versioned `DiscoverOptions`, `DiscoverResponse` (`schema_version: "1"`), `RunRequest`, `RunResponse`, `PermissionMode` (`deny` default, `allow`), and redacted agent/provider views (zero API keys/tokens).
- `internal/runner/runner.go` implementing `Discover(ctx, opts)` (works even when config dir does not exist) and `Run(ctx, req, onEvent)` (resolves ACP or OpenAI-compatible provider, validates model when configured, executes one turn, handles permission prompts per `PermissionMode`, cancels and calls `provider.Stop` on timeout/completion).
- `internal/runner/runner_test.go` with unit tests using fake scanner and fake `agent.AgentProvider`.

## Sub-tasks

1. Define `internal/runner/types.go` with `schema_version: "1"` JSON structs, `PermissionMode` (`deny`/`allow`), and secret-free provider/agent summaries.
2. Implement `Discover` and `Run` in `internal/runner/runner.go` using only `internal/config`, `internal/discovery`, and `internal/agent`, ensuring clean `provider.Stop` cleanup on completion, error, or timeout.
3. Add race-safe unit tests in `internal/runner/runner_test.go` covering missing config dir, discovery merge, unknown agent/model errors, streaming event callbacks, permission allow/deny, timeout cancellation, and secret redaction.

## Acceptance criteria

- [ ] `internal/runner` compiles with zero transitive imports of `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/store`, `internal/transport`, or `internal/webui`. Evidence: `go list -deps ./internal/runner` check in test/command output.
- [ ] `Discover` succeeds when the config directory is absent and never leaks provider API keys/secrets in `DiscoverResponse`. Evidence: `go test -race ./internal/runner/...`.
- [ ] `Run` aggregates single-turn output, enforces `PermissionMode` (`deny` by default), emits normalized events when streaming callback is set, and always invokes `Stop` on completion or timeout. Evidence: `go test -race ./internal/runner/...`.
- [ ] Connected packages (`internal/agent`, `internal/discovery`, `cmd/roam`) remain green with zero regressions. Evidence: `go test -race ./internal/agent/... ./internal/discovery/... ./cmd/roam/...`.

## Test strategy

Run `go test -race ./internal/runner/... ./internal/agent/... ./internal/discovery/... ./cmd/roam/...` and verify `go list -deps ./internal/runner` excludes `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, and `internal/webui`.
