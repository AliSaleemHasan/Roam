# Code elevation — internal/logging and Makefile

- Date: 2026-11-23
- Mode: auto-apply
- Scope: `internal/logging/redact.go`, `internal/logging/logger.go`, `Makefile`

## Summary
Reviewed the secret-redacting `slog.Handler`, JSON logger constructor, and `Makefile` against all 13 dimensions. The dominant design risk was a secret-leak bypass in `scrubValue` for `slog.KindAny` values containing pointers or custom `json.Marshaler`/`encoding.TextMarshaler` implementations, plus a nil-handler panic in `NewRedactingHandler`. `internal/logging/logger.go` and `Makefile` had no `MUST-FIX` findings.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 0 / 0

## Findings

### [MUST-FIX] Security anti-patterns — Secret leak through `slog.KindAny` pointer fields and custom marshalers
- File: `internal/logging/redact.go:83-104`
- Smell: `scrubValue` only checked `fmt.Sprint(val)` for non-`error`, non-`fmt.Stringer` `slog.KindAny` values. `fmt.Sprint` prints pointer addresses (`0xc000...`) rather than dereferenced values and bypasses `json.Marshaler`/`encoding.TextMarshaler`, allowing `slog.JSONHandler` to serialize raw secrets in plaintext JSON.
- Change: Added `json.Marshal(val)` inspection before the `fmt.Sprint(val)` fallback; if scrubbing alters the marshaled JSON, return `slog.StringValue(scrubbed)`.
- Status: applied (`43f0033`)

### [MUST-FIX] Liskov Substitution (LSP) — `NewRedactingHandler(nil, secrets)` panics on all `slog.Handler` methods
- File: `internal/logging/redact.go:116-124`
- Smell: Passing a `nil` inner `slog.Handler` returned a `*redactingHandler` that panicked with a nil-pointer dereference on `Enabled`, `Handle`, `WithAttrs`, and `WithGroup`, unlike `NewLogger` which guards `w == nil` with `io.Discard`.
- Change: Guarded `inner == nil` in `NewRedactingHandler` by defaulting to `slog.DiscardHandler`.
- Status: applied (`e6d2fd8`)

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" make test && PATH="/home/ash/.local/go/bin:$PATH" make test-race && PATH="/home/ash/.local/go/bin:$PATH" make vet` — passed (exit 0; `internal/logging` and `cmd/roam` green under normal and `-race` runs, `go vet ./...` clean).

## Follow-ups
None.
