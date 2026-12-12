---
id: issue-133
title: Run goreleaser check from Make and CI
parent: null
branch: issue/issue-133
deps: []
source_tasks: [task-002]
domain: infra
---

# issue-133: Run goreleaser check from Make and CI

## Intent

`.goreleaser.yaml` is already valid, and `goreleaser check` was not run in the last validation. Add a Make target and a CI step that run `goreleaser check`. The command exits 0 when the checkout has a git remote.

## Inputs

- `.goreleaser.yaml` with archive ids `roam` and `roam-runner`.
- `.github/workflows/release.yml`, which uses `goreleaser/goreleaser-action@v6`, `version: "~> v2"`, and `args: release --clean`.
- `.github/workflows/ci.yml` verify job.
- GoReleaser v2.20.6. On this checkout, which has no git remote, `check` exits 1 with `scm releases: no remote configured to list refs from`. A clone whose `origin` points at the repo path exits 0.

## Outputs

- `Makefile` target `goreleaser-check`, listed in `.PHONY`, recipe `goreleaser check`.
- `.github/workflows/ci.yml` step using `goreleaser/goreleaser-action@v6`, `distribution: goreleaser`, `version: "~> v2"`, `args: check`. No `GITHUB_TOKEN`.

## Sub-tasks

1. No new env var and no token. The local command is `make goreleaser-check` with GoReleaser v2 on `PATH`.
2. Add that target without changing `build` or `build-runner`.
3. Add the CI check step to the verify job. Leave `release.yml` on `args: release --clean`.

## Acceptance criteria

- [ ] `make goreleaser-check` runs `goreleaser check` and exits 0 on a checkout that has a git remote. Evidence: stdout contains `configuration file(s) validated`.
- [ ] `.github/workflows/ci.yml` contains that check step with `args: check` and no `GITHUB_TOKEN`. `.github/workflows/release.yml` still contains `args: release --clean`.
- [ ] Archive ids stay `roam` and `roam-runner`. Evidence: `go test -count=1 ./cmd/roam-runner/ -run 'TestMakefileBuildRunner|TestGoreleaserRoamRunner|TestGoreleaserRoamBuild'` exits 0, and `cmd/roam-runner/release_test.go` is unchanged.
- [ ] `make build` and `make build-runner` still exit 0. `./bin/roam-runner --version` prints `roam-runner 0.1.0-dev`.

## Test strategy

Install GoReleaser v2.20.6 or any `~> v2` binary on `PATH` if `goreleaser` is missing. Do not commit the binary and do not add it to `go.mod`. Run `make goreleaser-check` from a checkout that has `origin`. This working tree has no remote, so a local clone with `origin` is the proof when the main checkout still has none. Do not add a remote as a committed file. Then run `make build`, `make build-runner`, and the three `cmd/roam-runner` release tests. Proof is the command output, outside git.
