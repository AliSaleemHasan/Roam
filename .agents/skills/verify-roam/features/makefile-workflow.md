# Makefile build, test, race, and vet workflow

The `Makefile` gives contributors single-command entry points to compile a static (`CGO_ENABLED=0`) `bin/roam` binary, run the unit test suite, run tests under the Go race detector, and run `go vet` across all packages.

## Sub-features

- `make-build` compiles `./cmd/roam` with `CGO_ENABLED=0` to `bin/roam` with zero compiler warnings.
- `make-test` executes `go test ./...` across all packages and passes.
- `make-test-race` executes `go test -race ./...` across all packages and passes with zero data races.
- `make-vet` executes `go vet ./...` across all packages with zero diagnostics.

## How to get to it (user POV)

- Run `make build` in the repository root.
- Run `make test` in the repository root.
- Run `make test-race` in the repository root.
- Run `make vet` in the repository root.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- Go is installed on `PATH` or at `/home/ash/.local/go/bin/go`, and `git` is available on `PATH` (used by `cmd/roam`, `internal/vcs`, and `internal/mcp` tests).
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK` (after `launch`).

- **Static build.** Build the CLI binary. Run `.agents/skills/verify-roam/scripts/control-roam.sh make --evidence "$ROAM_VERIFY_EVIDENCE/makefile-workflow/build.txt" -- build`. Exit code is `0`, `CGO_ENABLED=0 go build -o bin/roam ./cmd/roam` completes with no warnings on stderr, and `./bin/roam` is a non-empty executable.
- **Unit tests.** Run the full Go test suite. Run `.agents/skills/verify-roam/scripts/control-roam.sh make --evidence "$ROAM_VERIFY_EVIDENCE/makefile-workflow/test.txt" -- test`. Exit code is `0` and all fourteen tested packages (`cmd/roam`, `internal/agent`, `internal/auth`, `internal/config`, `internal/discovery`, `internal/forge`, `internal/logging`, `internal/mcp`, `internal/server`, `internal/session`, `internal/skill`, `internal/store`, `internal/transport`, `internal/vcs`) report `ok`.
- **Race detector.** Run tests with `-race`. Run `.agents/skills/verify-roam/scripts/control-roam.sh make --evidence "$ROAM_VERIFY_EVIDENCE/makefile-workflow/test-race.txt" -- test-race`. Exit code is `0` and no `WARNING: DATA RACE` lines appear.
- **Static analysis.** Run `go vet`. Run `.agents/skills/verify-roam/scripts/control-roam.sh make --evidence "$ROAM_VERIFY_EVIDENCE/makefile-workflow/vet.txt" -- vet`. Exit code is `0` and stderr is empty.

## Gotchas

- `make` uses `GO ?= go`. In non-interactive shells where `/home/ash/.local/go/bin` is not on `PATH`, plain `make test` fails with `go: not found` unless you run via `control-roam.sh make` or pass `GO=/home/ash/.local/go/bin/go`.
- `go test ./...` caches passing test results (`(cached)`). To force fresh execution when verifying a code or environment change, run `PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./...`.
- `make test-race` compiles with cgo enabled for the race detector and takes longer than `make test`; allow a few extra seconds on cold caches.
- `make build` writes to `bin/roam` (gitignored); verify `git status --short` stays clean after building.
