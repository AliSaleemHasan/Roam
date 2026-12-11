# Code elevation — docs/roam-runner.md

- Date: 2026-12-12
- Mode: auto-apply
- Scope: `docs/roam-runner.md`, checked against `cmd/roam-runner/cli.go` and `cmd/roam-runner/e2e_test.go`

## Summary
Reviewed the batch-apply caller guide as a contract, not as a design of the CLI. `discover` and `run` flags, JSON and NDJSON field names, permission modes, prompt sources, and exit codes `0`, `1`, `2`, and `124` match what `run` accepts and returns. The Python `subprocess.run` example uses only flags the binary parses. `schema_version` `"1"`, the word exit, those four codes, and the strings `subprocess.run` and `batch-apply` are present, which is what `TestE2EBatchApplyGuide` requires.

No guide sentence tells a caller to pass a flag, command, or combination the binary rejects. No test-required exit code is missing. Single responsibility, open-closed, Liskov, interface segregation, dependency inversion, cyclomatic complexity, and data-access performance do not apply to this markdown file. There is no injection, secret, or authz instruction in the guide. The install paragraphs name `make build-runner` and a release archive that this checkout does not ship; that is outside the binary contract and was left unchanged.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — install commands are not the binary contract
- File: `docs/roam-runner.md:9`
- Smell: The guide says to run `make build-runner` and to download a GitHub Release archive whose id is `roam-runner`. This checkout's Makefile has no `build-runner` target, and `.goreleaser.yaml` only builds `id: roam`. The same paragraph also gives the working `CGO_ENABLED=0 go build -o bin/roam-runner ./cmd/roam-runner` line. Neither claim is a flag the `roam-runner` binary rejects, and `TestE2EBatchApplyGuide` does not require them.
- Change: Not applied. Packaging belongs to the release task, not this guide pass.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — discover deadline is exit 1, and longer timeouts stay capped
- File: `docs/roam-runner.md:29`, `docs/roam-runner.md:99`
- Smell: "exit 124 is a timeout" is easy to read as every deadline. A `discover` deadline is `writeDiscoverFailure`: exit `1` and the discover error object, which the exit `1` bullet already covers. `run` timeout is the only exit `124`, and the guide says that result is a run object with status `timeout`. Separately, `loadCatalog` still applies its own 6s scan deadline when the CLI calls `Discover`, so `--timeout` values above `6s` do not extend discovery. The binary accepts those values; it does not reject them. Exit codes `0`, `1`, `2`, and `124` are all stated.
- Change: Not applied. A clarification would help, but it is not a rejected invocation or a hidden test-required code.
- Status: deferred

### [NICE-TO-HAVE] Naming — version aliases are omitted
- File: `docs/roam-runner.md:20`
- Smell: The guide shows `roam-runner --version`. The binary also accepts `version` and `-version`, prints `roam-runner` plus the version string, and exits `0`. Callers who follow the guide are not rejected.
- Change: Not applied.
- Status: deferred

## Tests
`go test -race ./cmd/roam-runner/ -run TestE2E`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam-runner  5.608s
```

No test file was edited. `docs/roam-runner.md` was not edited, so the strings `TestE2EBatchApplyGuide` locks stayed in place.

## Follow-ups
- Add `make build-runner` and a `roam-runner` archive only in the release task. Do not invent those from this guide.
- If discover `--timeout` should outlast 6s, change `loadCatalog` so an existing deadline is kept. That is the deferred CLI note in `docs/reviews/review-2026-12-11-roam-runner.md`, not a guide patch.
- No public API renames.
