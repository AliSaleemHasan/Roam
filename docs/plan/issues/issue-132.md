---
id: issue-132
title: Delete e2e tests that require the removed pair query URL
parent: null
branch: issue/issue-132
deps: []
source_tasks: [task-001]
domain: test
---

# issue-132: Delete e2e tests that require the removed pair query URL

## Intent

`make test` fails because three Go end-to-end tests still wait for a printed `/pair?code=` URL. `roam up --lan` now prints `/pair/<token>`. Delete those tests. Leave `?code=` pairing and every passing test in place.

## Inputs

- `test/e2e/journey_handoff_test.go` (`TestJourneyHandoffRecoversEditInWorktree`, `TestWebSocketReconnectReplaysMissedEventsOnce`, `pairURLPattern`).
- `test/e2e/security_test.go` (`TestSecurityNegativeCases`).
- Failure evidence: `/tmp/roam-verify-evidence-layer-130-131/roam-runner/make-test.stdout`. Each failure is `roam up did not become ready` while stdout contains `/pair/<token>`.

## Outputs

- `test/e2e/journey_handoff_test.go` removed.
- `test/e2e/security_test.go` removed.
- `test/e2e/real_ui_e2e_test.mjs` and `test/e2e/real_grok_and_nongit_ui_test.mjs` unchanged.

## Sub-tasks

1. Name the removed cases: `TestJourneyHandoffRecoversEditInWorktree`, `TestWebSocketReconnectReplaysMissedEventsOnce`, and `TestSecurityNegativeCases`. Their shared fixture is the ready-pattern `https?://127.0.0.1:<port>/pair?code=<token>`.
2. Delete both Go files, including `TestMain` and the helpers used only by those cases. Add no fixture.
3. Run `make test` from the repo root. Evidence stays outside git.

## Acceptance criteria

- [ ] `test/e2e` has no `*_test.go` files. `go test ./...` does not list `github.com/AliSaleemHasan/roam/test/e2e`. Evidence: `make test` exits 0.
- [ ] The diff does not modify any existing test file. `cmd/roam/up_test.go`, `cmd/roam/up_lan_test.go`, `cmd/roam/startup_ux_test.go`, `cmd/roam-runner/release_test.go`, and `web/src/pages/PairPage.test.tsx` stay byte-for-byte.
- [ ] Printed `/pair/<token>` still holds. Evidence: `go test -count=1 ./cmd/roam/ -run 'TestUpLANPrintsPairURLAndReturnsOnCancel|TestUpLANBindLANPrintsLaptopAndPhoneURLs|TestUpLANBindLANServesPhoneAndRejectsForeignOrigin'` exits 0.
- [ ] `?code=` pairing stays. The diff does not touch `web/`, and `web/src/pages/PairPage.test.tsx` still contains `/pair?code=`.

## Test strategy

Run `make test` with `PATH` including the Go toolchain. The command is `go test ./...`. Input is the repo after the two Go files are gone. Proof is the command exit code. Also run the three named `cmd/roam` tests above. Do not run a browser pass. Do not add a replacement journey.
