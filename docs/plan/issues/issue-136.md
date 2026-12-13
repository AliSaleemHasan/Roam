---
id: issue-136
title: Isolate non-discovery roam up tests from host agents and providers
parent: null
branch: issue/issue-136
deps: []
source_tasks: [task-003]
domain: test
---

# issue-136: Isolate non-discovery roam up tests from host agents and providers

## Intent

`TestNoPairOmitsQRAndRejectsPair` in `cmd/roam/up_test.go` fails with a 2s context deadline error whenever real CLI agents (such as `agy` or `grok`) are on the host `PATH`, because `serveUp` runs `syncStartupCatalog` (6s budget / 5s ACP probe) before listening and `isolateHome` only isolates `HOME`, not `PATH` or localhost Ollama/LM Studio HTTP probes. Isolate non-discovery `cmd/roam` `roam up` tests from host `PATH` agents and localhost providers so `go test -race ./...` is fast and deterministic on both developer machines and CI runners without weakening real startup discovery.

## Inputs

- `cmd/roam/up_test.go` (`isolateHome`, `TestUpLANPrintsPairURLAndReturnsOnCancel`, `TestNoPairOmitsQRAndRejectsPair`)
- `cmd/roam/up_discovery_test.go` (`stubLocalDiscoveryHTTP`)
- `cmd/roam/up_lan_test.go` (`TestUpLANBindLANPrintsLaptopAndPhoneURLs`)
- `cmd/roam/up_lan_cookie_test.go`
- `cmd/roam/startup_ux_test.go` (`TestUpLANBindLANServesPhoneAndRejectsForeignOrigin`)
- `cmd/roam/pair_e2e_test.go`, `cmd/roam/session_start_e2e_test.go`
- Connected real-discovery tests to leave untouched: `cmd/roam/real_up_discovery_test.go`, `cmd/roam/up_discovery.go`

## Outputs

- Dedicated test helper in `cmd/roam/up_test.go` (e.g., `isolateUpEnv(t)`) that isolates `HOME`, sets `PATH` to an empty temp directory, and calls `stubLocalDiscoveryHTTP(t, "", "")`
- Non-discovery `roam up` tests in `cmd/roam/up_test.go`, `up_lan_test.go`, `up_lan_cookie_test.go`, `startup_ux_test.go`, `pair_e2e_test.go`, and `session_start_e2e_test.go` updated to use `isolateUpEnv(t)`
- Regression check confirming `TestNoPairOmitsQRAndRejectsPair` and `TestUpLANPrintsPairURLAndReturnsOnCancel` do not probe host `PATH` agents and complete well under their 2s deadlines

## Sub-tasks

1. Define `isolateUpEnv(t)` in `cmd/roam/up_test.go` (isolating `HOME`, empty `PATH` via `t.TempDir()`, and `stubLocalDiscoveryHTTP(t, "", "")`) without modifying `isolateHome` callers that need real `PATH` tools or custom `PATH` setup.
2. Switch the non-discovery `roam up` tests (`up_test.go`, `up_lan_test.go`, `up_lan_cookie_test.go`, `startup_ux_test.go`, `pair_e2e_test.go`, `session_start_e2e_test.go`) to `isolateUpEnv(t)`.
3. Verify both normal host-`PATH` (`go test -race -count=1 ./cmd/roam`) and clean-CI (`env -i ... go test -race -count=1 ./...`) runs pass with zero timeouts while `real_up_discovery_test.go` and `up_discovery_test.go` remain unchanged and passing.

## Acceptance criteria

- [ ] `TestNoPairOmitsQRAndRejectsPair` and `TestUpLANPrintsPairURLAndReturnsOnCancel` pass reliably under a host `PATH` containing real `agy`/`grok` binaries without increasing their 2s deadline. Evidence: `go test -race -count=3 ./cmd/roam -run 'TestNoPairOmitsQRAndRejectsPair|TestUpLANPrintsPairURLAndReturnsOnCancel'` exits 0.
- [ ] All non-discovery `roam up` tests in `up_lan_test.go`, `up_lan_cookie_test.go`, `startup_ux_test.go`, `pair_e2e_test.go`, and `session_start_e2e_test.go` are isolated from host `PATH` agents and localhost Ollama/LM Studio probes. Evidence: `go test -race -count=1 ./cmd/roam` exits 0 on the developer machine.
- [ ] Connected feature — `serveUp` synchronous startup discovery and real host ACP discovery are unchanged. Evidence: `cmd/roam/up.go`, `cmd/roam/up_discovery.go`, and `cmd/roam/real_up_discovery_test.go` are unmodified, and `go test -race -count=1 ./cmd/roam -run 'TestRealUp|TestUpStartupDiscovery|TestAutoDiscovery'` exits 0.
- [ ] Connected feature — Full CI test suite passes in a clean CI-like environment (after `issue-134` is merged). Evidence: `env -i HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$(dirname $(which go))" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" go test -race -count=1 ./cmd/roam` exits 0.

## Test strategy

Run `go test -race -count=3 ./cmd/roam -run 'TestNoPairOmitsQRAndRejectsPair|TestUpLANPrintsPairURLAndReturnsOnCancel'` with the normal host `PATH` (where `agy` and `grok` exist), then run full `go test -race -count=1 ./cmd/roam` with normal `PATH` and again with the clean-CI `env -i` environment. Do not modify `cmd/roam/up.go`, `cmd/roam/up_discovery.go`, or `cmd/roam/real_up_discovery_test.go`. Proof is command exit status 0 and timing output outside git.
