# Code elevation — removed pair-query e2e files

- Date: 2026-12-12
- Mode: auto-apply
- Scope: diff `5caa413ba9f61c46c52eaefb0e227e5cea93b392...HEAD` (`cmd/roam/removed_pair_e2e_files_test.go` added; `test/e2e/journey_handoff_test.go` and `test/e2e/security_test.go` deleted). Production packages were not changed. Tests were not edited.

## Summary
Reviewed the issue-132 diff against all 13 dimensions. The only added code is `TestRemovedPairQueryE2EFilesStayDeleted`, which walks up from the working directory to `go.mod` and fails if either deleted path is still present. The deleted files were `package e2e` process tests. Their ready-pattern was `https?://127.0.0.1:<port>/pair?code=<token>` (`pairURLPattern` in the journey file). `roam up` prints `/pair/<token>`. Restoring those files would wait on a line the process no longer prints. That is not a fix, and this pass did not restore them.

No production type, handler, or authz check changed. Single responsibility holds: the new test only asserts those two paths are absent. Open-closed, Liskov, and interface segregation do not apply; the diff adds no variant switch, subtype, or interface. Dependency inversion does not apply; the test uses `os` and `path/filepath` and does not import a client. Naming matches the removed print. There is no nesting that hides a branch, no new write path, no query, and no cache. `?code=` pairing stays in the phone page (`web/src/pages/PairPage.test.tsx` still contains `/pair?code=`). The diff does not touch `web/`. Unit tests still cover WhoIs rejection, burned tokens, pair rate limit, cross-origin rejection, handoff, and websocket replay. `test/e2e` has no remaining `*_test.go`. The two `.mjs` files are unchanged and do not contain `/pair?code=`.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — the module-root walk is copied glue
- File: `cmd/roam/removed_pair_e2e_files_test.go:30`
- Smell: `removedPairE2ERepoRoot` repeats the getwd-and-walk-to-`go.mod` loop already in `internal/mcp/no_forge_test.go`. It is a few lines of test glue with one caller. `cmd/roam/main_test.go` uses a different `../..` root because that file is `package main_test`.
- Change: Not applied. A shared helper for one caller is not justified, and this pass does not edit tests.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a non-missing `go.mod` stat keeps walking
- File: `cmd/roam/removed_pair_e2e_files_test.go:37`
- Smell: The walk returns on a nil `Stat` error and otherwise climbs. A permission or other error on an existing `go.mod` is treated like a missing file. The test still fatals when no `go.mod` exists, and the two path checks below report a non-`IsNotExist` error. `go test ./cmd/roam/` starts in this module, so the first readable `go.mod` is the repo root. The same walk already exists in `internal/mcp/no_forge_test.go`.
- Change: Not applied. Distinguishing `fs.ErrNotExist` from other stat errors would be a test edit.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./cmd/roam/ -run 'TestRemovedPairQueryE2EFilesStayDeleted|TestUpLANPrintsPairURLAndReturnsOnCancel|TestUpLANBindLANPrintsLaptopAndPhoneURLs|TestUpLANBindLANServesPhoneAndRejectsForeignOrigin'`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam  3.845s
```

No test file was edited. No production file was edited.

## Follow-ups
- Do not restore `test/e2e/journey_handoff_test.go` or `test/e2e/security_test.go`. A later plan can rewrite handoff, replay, and security journeys against the printed `/pair/<token>` URL. That is not a local refactor of this diff.
- No public API renames.
