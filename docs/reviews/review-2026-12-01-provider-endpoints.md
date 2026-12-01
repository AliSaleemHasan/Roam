# Code elevation — issue-068 provider connect & capability rescan endpoints

- Date: 2026-12-01
- Mode: auto-apply
- Scope: `internal/server/handlers_providers.go`, `internal/server/handlers_projects.go`, `cmd/roam/up_discovery.go`, `cmd/roam/up.go`

## Summary
Reviewed the `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` HTTP handlers and `roam up` catalog controller callbacks against all 13 dimensions of `analysis-checklist.md`. The architecture cleanly separates HTTP validation/error mapping (`internal/server`) from probing/persistence/reload (`cmd/roam`), keeps network probing outside the catalog mutex, enforces RFC 9457 error responses, and bounds probe timeouts (3s) and response bodies (1 MiB). The single dominant design risk was duplicated security policy for rejecting inline secrets in `api_key_env`, which has been consolidated into `internal/config`.

## Counts
- MUST-FIX found / applied: 1 / 1
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [MUST-FIX] 6. DRY and KISS — Duplicated env-var and inline-secret security policy
- File: `internal/server/handlers_providers.go:19-40`, `internal/server/handlers_providers.go:150-165`
- Smell: `providerEnvPattern`, `inlineSecretPrefixes`, and `looksLikeProviderInlineSecret` duplicated `envVarNamePattern`, `inlineSecretPrefixes`, `isValidEnvVarName`, and `looksLikeInlineSecret` verbatim from `internal/config/secrets.go`. Duplicating security policy risks silent drift if new secret prefixes are added.
- Change: Exported `config.ValidateEnvVarName(name string) bool` in `internal/config/secrets.go`, updated `internal/config/loader.go` to call it, and replaced the duplicated regex/prefix list/helper in `internal/server/handlers_providers.go` with `config.ValidateEnvVarName(req.APIKeyEnv)`.
- Status: applied

### [NICE-TO-HAVE] 6. DRY and KISS — Minor YAML-persistence guard repetition
- File: `cmd/roam/up_discovery.go:173-182`
- Smell: `catalogController.Rescan` repeats the `len(merged) > 0 && catalogNeedsWrite(...)` guard already expressed in `persistCatalogFile` (returning errors instead of warning to `stderr`).
- Change: Deferred (NICE-TO-HAVE only; `auto-apply` was scoped to MUST-FIX).
- Status: deferred

## Tests
- `go vet ./internal/config/... ./internal/server/... ./cmd/roam/...` — passed (0 issues)
- `go test -race -count=1 ./internal/config/... ./internal/server/... ./cmd/roam/...` — passed (`internal/config` 1.034s, `internal/server` 7.467s, `cmd/roam` 17.713s)

## Follow-ups
None.
