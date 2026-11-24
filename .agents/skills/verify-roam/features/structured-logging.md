# Secret-redacting structured logger

The `internal/logging` package provides a JSON `slog` logger that scrubs registered secrets and known credential token patterns across messages, attributes, nested groups, errors, and structured values while preserving non-secret fields and log level filtering.

## Sub-features

- `log-registered-secrets` replaces registered secret strings with `[REDACTED]` in log messages, top-level attributes, `With` attributes, error values, and deeply nested groups.
- `log-token-prefixes` redacts known token shapes (`sk-...`, `ghp_...`, `glpat-...`, and `Bearer <token>`) even when not explicitly registered.
- `log-preserve-and-filter` preserves non-secret strings, numbers, booleans, and nested group structure while filtering records below the configured `slog.Level`.
- `log-nil-safety` safely handles a `nil` writer (`io.Discard`) or `nil` inner handler (`slog.DiscardHandler`) without panicking.

## How to get to it (user POV)

- Construct a logger in Go via `logging.NewLogger(w, level, secrets)` or wrap an existing handler with `logging.NewRedactingHandler(inner, secrets)`.
- Execute the package verification suite via `go test -v -count=1 -race ./internal/logging`.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- Go is installed on `PATH` or at `/home/ash/.local/go/bin/go`.
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK`.

- **Fresh verbose test run.** Execute all redaction and filtering behaviors without test caching. Run `.agents/skills/verify-roam/scripts/control-roam.sh gotest --evidence "$ROAM_VERIFY_EVIDENCE/structured-logging/go-test-race.txt" -- -v -count=1 -race ./internal/logging`. Exit code is `0` and all four tests (`TestLoggerRedactsRegisteredSecretsAcrossMessageAndNestedAttrs`, `TestLoggerRedactsKnownTokenPrefixes`, `TestLoggerPreservesNonSecretValuesAndLevelFiltering`, `TestMakefileDefinesRequiredTargets`) report `--- PASS`.
- **Makefile integration check.** Confirm the package passes under the repo's standard `make test-race` target. Run `.agents/skills/verify-roam/scripts/control-roam.sh make --evidence "$ROAM_VERIFY_EVIDENCE/structured-logging/make-test-race.txt" -- test-race`. Exit code is `0` and `github.com/AliSaleemHasan/roam/internal/logging` reports `ok`.

## Gotchas

- `internal/logging` is an internal Go package and is not yet wired to a CLI flag on `bin/roam`; it cannot be imported by a standalone `go run` script outside this module. Drive it via `control-roam.sh gotest -- -v -count=1 -race ./internal/logging` until `roam up` exposes live log output.
- Always pass `-count=1` when capturing fresh evidence so Go does not replay a `(cached)` test result.
- `Bearer <token>` redaction keeps the literal `Bearer ` prefix and replaces only the token payload with `[REDACTED]`.
- Registered empty-string secrets (`""`) are ignored so they do not corrupt output with `[REDACTED]` between every character.
- `log-nil-safety` guards (`nil` writer -> `io.Discard`, `nil` inner handler -> `slog.DiscardHandler`) exist in `internal/logging`, though the current unit suite exercises `NewLogger(&buf, ...)` directly.
