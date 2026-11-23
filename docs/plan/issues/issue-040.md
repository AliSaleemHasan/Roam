---
id: issue-040
title: Configure GitHub Actions CI and CGO_ENABLED=0 release pipeline
parent: null
branch: issue/issue-040
deps: [issue-037, issue-039]
source_tasks: [task-018]
domain: infra
---

# issue-040: Configure GitHub Actions CI and CGO_ENABLED=0 release pipeline

## Intent
Automate verification on every push/PR (`go test -race`, `go vet`, PWA Vitest + build, `site/` build) and produce reproducible `CGO_ENABLED=0` single binaries for Linux, macOS, and Windows plus static `site/` deployment.

## Inputs
- `issue-037` (`site/`), `issue-039` (`test/e2e/`)

## Outputs
- `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.goreleaser.yaml`

## Sub-tasks
1. Create `.github/workflows/ci.yml` building `web/`, running Vitest + `tsc --noEmit`, running `go vet` + `go test -race ./...`, and building `site/`.
2. Create `.goreleaser.yaml` and `.github/workflows/release.yml` building `CGO_ENABLED=0` single binaries (`linux/amd64`, `linux/arm64`, `darwin/arm64`, `darwin/amd64`, `windows/amd64`) with embedded `web/dist` and SHA-256 checksums.
3. Add a `site/` static Pages deploy workflow triggered on release tags / `main` changes under `site/`.

## Acceptance criteria
- [ ] Workflow YAML and `.goreleaser.yaml` pass syntax validation with zero hardcoded secrets.
- [ ] Local cross-compile check (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/roam` and `GOOS=darwin GOARCH=arm64`) succeeds.
- [ ] Release artifacts include embedded PWA assets and SHA-256 checksum manifest.

## Test strategy
Validate workflow/GoReleaser YAML syntax and run local cross-compilation smoke builds for Linux, macOS, and Windows targets.
