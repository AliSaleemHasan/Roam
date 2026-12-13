# Code elevation — issue-134 remove unused VCS MCP tools

- Date: 2026-12-13
- Mode: auto-apply
- Scope: `internal/mcp/registry.go` and the `internal/mcp/` diff against `28df5ef418129e813a90de34fc05cfcd92b028ca` (`internal/mcp/registry.go`, `internal/mcp/no_forge_test.go`, `internal/mcp/no_vcs_tools_test.go`, and deletions of `internal/mcp/vcs_tools.go`, `internal/mcp/vcs_forge_tools.go`, `internal/mcp/vcs_forge_tools_test.go`).

## Summary
Reviewed `internal/mcp/registry.go` and the full `internal/mcp/` diff (plus immediate callers in `internal/mcp/skill_tools.go`, `internal/mcp/ui_tools.go`, `internal/mcp/server.go`, and `internal/agent/openai_loop.go`) against all 13 dimensions of `analysis-checklist.md`.

Deleting the unused `vcs.*` MCP tool files removes the `internal/vcs` dependency from `internal/mcp` and eliminates dead Git-executing tool handlers with zero remaining callers outside the new regression guard tests. Relocating `decodeToolArgs` into `internal/mcp/registry.go` next to `validateToolArgs` keeps argument validation and decoding cohesive for `skill_tools.go` and `ui_tools.go`. Concurrency (`sync.RWMutex` released before argument validation, handler invocation, and JSON marshaling), panic recovery, per-tool timeout enforcement, nil-receiver guards, and structured `*ToolError` encapsulation all hold. Open-closed, Liskov substitution, interface segregation, dependency inversion, security, testability, and performance/data access have no defects. Zero `[MUST-FIX]` findings were found; no production or test files were modified.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] 6. DRY and KISS — Duplicate module-root walk helper in `mcp_test`
- File: `internal/mcp/no_vcs_tools_test.go:16-32`
- Smell: `vcsGuardRepoRoot` repeats the `os.Getwd()` walk-to-`go.mod` logic already defined as `repoRoot` in `internal/mcp/no_forge_test.go:15-31` in the same `package mcp_test`.
- Change: Not applied. Minor test glue (`NICE-TO-HAVE` only; `auto-apply` is scoped to `MUST-FIX` and test files are not edited).
- Status: deferred

### [NICE-TO-HAVE] 9. Error encapsulation — `decodeToolArgs` formats JSON decode errors with `%v` instead of `%w`
- File: `internal/mcp/registry.go:327-332`
- Smell: `fmt.Errorf("%w: %v", ErrInvalidArguments, err)` preserves `ErrInvalidArguments` for `errors.Is` but drops the underlying `json` error from the unwrap chain. Relocated verbatim from the deleted `vcs_forge_tools.go`; all callers (`normalizeInvokeError`, `toolErrorToRPCError`) only inspect `ErrInvalidArguments` and `*ToolError`.
- Change: Not applied (`NICE-TO-HAVE` only; `auto-apply` is scoped to `MUST-FIX`).
- Status: deferred

## Tests
- `go vet ./...` — passed (exit 0, no output)
- `go test -race -count=1 ./internal/mcp ./internal/agent` — passed (`internal/mcp` 1.395s, `internal/agent` 19.076s)
- `env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" go test -race -count=1 ./internal/mcp` — passed (`internal/mcp` 1.531s)

No production files or test files were edited.

## Follow-ups
None. No public API renames.
