# Code elevation — isolate non-discovery roam up tests

- Date: 2026-12-13
- Mode: auto-apply
- Scope: diff `28df5ef418129e813a90de34fc05cfcd92b028ca..HEAD` (`cmd/roam/up_test.go`, `cmd/roam/up_lan_test.go`, `cmd/roam/up_lan_cookie_test.go`, `cmd/roam/startup_ux_test.go`, `cmd/roam/pair_e2e_test.go`, `cmd/roam/session_start_e2e_test.go`, and added `cmd/roam/up_isolation_test.go`). No production files were changed. No test files were edited in this pass.

## Summary
Reviewed the `issue-136` diff against all 13 dimensions. The change introduces `isolateUpEnv(t)` in `cmd/roam/up_test.go` to isolate `HOME`, override `PATH` with an empty `t.TempDir()`, and stub localhost Ollama/LM Studio discovery probes via `stubLocalDiscoveryHTTP(t, "", "")`, then switches all 7 non-discovery `roam up` tests to it while adding regression coverage in `cmd/roam/up_isolation_test.go`.

Single responsibility holds: `isolateUpEnv` composes `isolateHome`, empty `PATH`, and `stubLocalDiscoveryHTTP` without breaking existing `isolateHome` callers that need real `PATH` tools or custom discovery stubs. Open-closed, Liskov substitution, interface segregation, and dependency inversion do not apply (no interfaces, subtypes, variant switches, or production client wiring added). Naming is clear, control flow is flat, errors fail directly via `t.Fatalf` with captured output, and shell scripts written in `up_isolation_test.go` single-quote escape all test-controlled paths and JSON payloads with no untrusted input, secrets, or authz/data-access changes. `stubLocalDiscoveryHTTP` chains and restores `http.DefaultTransport` in LIFO `t.Cleanup` order safely across sequential `t.Setenv` subtests, and `cmd/roam/up.go`, `cmd/roam/up_discovery.go`, and `cmd/roam/real_up_discovery_test.go` remain unmodified.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — fake ACP script helper duplicates `writeFakeACPBinary`
- File: `cmd/roam/up_isolation_test.go:36`
- Smell: `writeMarkerACPBinary` repeats the JSON-RPC ACP stub script from `writeFakeACPBinary` (`cmd/roam/up_discovery_test.go:83`), adding only a marker-file write. This is small test-helper glue with a single caller rather than duplicated policy.
- Change: Not applied. NICE-TO-HAVE only, and this pass does not edit test files.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — `writeMarkerACPBinary` indexes `models[0]` without an empty-slice check
- File: `cmd/roam/up_isolation_test.go:52`
- Smell: `models[0]` would panic if a future caller passed an empty slice, matching `writeFakeACPBinary` in `cmd/roam/up_discovery_test.go:99`. The helper is unexported and has one caller passing a non-empty literal slice.
- Change: Not applied. NICE-TO-HAVE only, and this pass does not edit test files.
- Status: deferred

## Tests
`go vet ./cmd/roam` -> exit 0.

`go test -race -count=1 ./cmd/roam -run 'TestNoPairOmitsQRAndRejectsPair|TestUpLANPrintsPairURLAndReturnsOnCancel|TestIsolateUpEnv|TestNonDiscoveryUpTests|TestUpIsolation'`

```
ok  	github.com/AliSaleemHasan/roam/cmd/roam	1.864s
```

No test file was edited. No production file was edited.

## Follow-ups
- None. No public API renames.
