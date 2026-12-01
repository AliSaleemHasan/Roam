---
id: issue-074
title: Rebuild embedded PWA and verify clean build after forge removal
parent: issue-073
branch: issue/issue-073
deps: [issue-073]
source_tasks: [task-004]
domain: test
---

# issue-074: Rebuild embedded PWA and verify clean build after forge removal

## Intent

After removing forge fields from `web/` and cleaning `internal/forge`, `internal/discovery`, `internal/mcp`, and `internal/server`, the embedded PWA bundle in `internal/webui/dist` must be rebuilt and the entire repository verified end-to-end.

## Inputs

- Cleanup changes from `issue-071`, `issue-072`, and `issue-073`
- `Makefile` (`build-pwa`, `test-race`, `vet`)

## Outputs

- Updated `internal/webui/dist` embedded bundle compiled into `bin/roam`.
- Verified clean `go vet`, `go test -race ./...`, `go test -tags embedweb ./cmd/roam/...`, `npm --prefix web test`, and `site` test runs.

## Sub-tasks

1. Run `make build-pwa` to sync `internal/webui/dist` and compile `bin/roam` with `-tags embedweb`.
2. Run `go vet ./...`, `go test -race ./...`, and `go test -tags embedweb -race ./cmd/roam/...`.
3. Run `npm --prefix web test` and `node --test site/tests/site.test.mjs` and confirm zero remaining `internal/forge` or `drone/go-scm` references.

## Acceptance criteria

- [ ] `make build-pwa` succeeds cleanly.
- [ ] `go vet ./...`, `go test -race ./...`, and `go test -tags embedweb -race ./cmd/roam/...` pass.
- [ ] `npm --prefix web test` and `site` tests pass with zero dead forge references remaining.

## Test strategy

Execute the full Go, embedded PWA, web, and site test commands listed in Sub-tasks.
