---
id: issue-043
title: Add Makefile dev-phone shortcut and startup UX verification tests
parent: null
branch: issue/issue-043
deps: [issue-041, issue-042]
source_tasks: [task-021]
domain: infra
---

# issue-043: Add Makefile dev-phone shortcut and startup UX verification tests

## Intent
Provide one-command `make dev` (laptop loopback) and `make dev-phone` (builds/embeds PWA and runs `roam up --lan --bind-lan`) targets plus a `roam up` startup UX integration test so developers can spin up laptop + phone testing in seconds without memorizing flags.

## Inputs
- `Makefile`
- `cmd/roam/up.go` (with `issue-041` and `issue-042` merged)

## Outputs
- Updated `Makefile` with `dev` and `dev-phone` phony targets
- Integration test in `cmd/roam/startup_ux_test.go` verifying `roam up --lan --bind-lan` serves the PWA and accepts pairing over the LAN origin

## Sub-tasks
1. Add `dev` (`build-pwa` + `./bin/roam up --lan`) and `dev-phone` (`build-pwa` + `./bin/roam up --lan --bind-lan`) targets to `Makefile`.
2. Add `cmd/roam/startup_ux_test.go` exercising `roam up --lan --bind-lan` end-to-end (startup banner, pairing code, HTTP health/PWA response, and origin enforcement).
3. Run `make test-race` and `make vet` to verify everything passes cleanly.

## Acceptance criteria
- [ ] `Makefile` defines `dev` and `dev-phone` targets in `.PHONY` and starts `roam up` cleanly.
- [ ] `cmd/roam/startup_ux_test.go` proves `roam up --lan --bind-lan` starts, prints laptop + phone URLs, and serves requests with valid pairing.
- [ ] `go test -race ./...` and `go vet ./...` pass with zero failures.

## Test strategy
Run `go test -race ./...`, `go vet ./...`, and `make -n dev-phone` to verify the dry-run recipe and end-to-end startup test.
