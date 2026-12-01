# Code elevation — issue-072 remove forge probing and forge fields

- Date: 2026-12-01
- Mode: auto-apply
- Scope: `internal/discovery/probes.go`, `internal/discovery/scanner.go`, `internal/discovery/cache.go`, `internal/server/handlers_projects.go`, `internal/server/live_catalog.go`, `cmd/roam/up_discovery.go`

## Summary
Reviewed the six production files modified by `issue-072` against all 13 dimensions of `analysis-checklist.md`. Removing forge CLI probing (`gh`, `glab`, `tea`) from `internal/discovery` and forge response/catalog fields from `internal/server` and `cmd/roam` simplified each file cleanly. Concurrency boundaries (`sync.WaitGroup`, `sync.RWMutex` snapshots cloned without holding locks across I/O), workspace path validation (`config.ValidateWorkspacePath`), RFC 9457 error responses, bounded probe timeouts/response bodies, and cursor pagination are all intact. Zero `[MUST-FIX]` findings were identified.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] 5. Dependency Inversion (DIP) — Direct `exec.CommandContext` in `initGitRepository`
- File: `internal/server/handlers_projects.go:387-399`
- Smell: `initGitRepository` invokes `exec.CommandContext(ctx, "git", "init", "-b", "main")` directly instead of going through `h.deps.Git` (`vcs.VCS`). Pre-existing and covered by integration tests.
- Change: Deferred (NICE-TO-HAVE only; `auto-apply` was scoped to MUST-FIX).
- Status: deferred

### [NICE-TO-HAVE] 6. DRY and KISS — Minor YAML-persistence guard repetition
- File: `cmd/roam/up_discovery.go:170-179`
- Smell: `catalogController.Rescan` repeats the `len(merged) > 0 && catalogNeedsWrite(...)` guard already expressed in `persistCatalogFile` (returning errors instead of warning to `stderr`).
- Change: Deferred (NICE-TO-HAVE only; `auto-apply` was scoped to MUST-FIX).
- Status: deferred

## Tests
- `go vet ./...` — passed (0 issues)
- `go test -race -count=1 ./internal/discovery/... ./internal/server/... ./internal/store/... ./cmd/roam/...` — passed (`internal/discovery` 2.194s, `internal/server` 7.594s, `internal/store` 1.967s, `cmd/roam` 17.692s)

## Follow-ups
None.
