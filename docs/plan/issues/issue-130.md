---
id: issue-130
title: Add roam-runner build target to Makefile and GoReleaser config
parent: null
branch: issue/issue-130
deps: [issue-129]
source_tasks: [task-003]
domain: infra
---

# issue-130: Add roam-runner build target to Makefile and GoReleaser config

## Intent

Expose `roam-runner` as a first-class local build target and standalone GitHub Release artifact alongside `roam`, so separate repositories like `batch-apply` can download and install only `roam-runner` without cloning the `roam` repo.

## Inputs

- `cmd/roam-runner` binary from `issue-129`.
- `Makefile` and `.goreleaser.yaml`.

## Outputs

- Updated `Makefile` adding `build-runner` (`CGO_ENABLED=0 $(GO) build -o bin/roam-runner ./cmd/roam-runner`) while preserving all existing targets (`build`, `build-pwa`, `test`, `test-race`, `vet`, `dev`, `dev-phone`).
- Updated `.goreleaser.yaml` adding a second build (`id: roam-runner`, `main: ./cmd/roam-runner`, `binary: roam-runner`, `CGO_ENABLED=0`, same OS/arch matrix) and archive entry publishing standalone `roam-runner` archives without changing `roam`'s existing archive.

## Sub-tasks

1. Add `build-runner` to `.PHONY` and build targets in `Makefile`.
2. Add the `roam-runner` build and archive entries to `.goreleaser.yaml` keeping the existing `roam` build and archive intact.
3. Validate `make build`, `make build-runner`, `go vet ./...`, and `.goreleaser.yaml` syntax (`goreleaser check` when available, plus YAML parse validation).

## Acceptance criteria

- [ ] `make build-runner` produces an executable `bin/roam-runner` that responds to `--version` and exits `0`, and is significantly smaller than the full `bin/roam` binary. Evidence: `make build && make build-runner && ./bin/roam-runner --version`.
- [ ] `.goreleaser.yaml` defines independent `roam` and `roam-runner` builds/archives with valid GoReleaser v2 YAML syntax. Evidence: `goreleaser check` (if installed) or YAML structure check + `go vet ./...`.
- [ ] Existing `Makefile` targets (`make build`, `make test`) continue to pass with zero regressions. Evidence: `make build && make test`.

## Test strategy

Run `make build`, `make build-runner`, `./bin/roam-runner --version`, `go vet ./...`, and `goreleaser check` (or Python `yaml.safe_load` check on `.goreleaser.yaml` if `goreleaser` is not installed locally).
