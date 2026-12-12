# Code elevation — goreleaser check

- Date: 2026-12-12
- Mode: auto-apply
- Scope: `Makefile` `goreleaser-check` target; `.github/workflows/ci.yml` GoReleaser check step. Compared with `.github/workflows/release.yml` and `.goreleaser.yaml`. Did not edit those files.

## Summary
Reviewed the new Make target and the CI verify step against all 13 dimensions. Liskov and interface segregation do not apply: these files declare a recipe and a job step, not types. Dependency inversion does not apply: the Makefile and the workflow are the adapters, and `cmd/roam-runner/goreleaser_check_test.go` already parses them. Cyclomatic complexity and error encapsulation do not apply: there is no branch and no swallowed error. The performance checklist (N+1 queries, unbounded lists, `SELECT *`, transactions across IO, uncached navigation fetches, `ScrollView` maps, cache `KEYS`) does not apply to a Makefile target or a workflow step.

`goreleaser-check` is one recipe, `goreleaser check`, and it is listed in `.PHONY`. `build` and `build-runner` are unchanged. The `roam-runner` build still has no `embedweb` tag. The CI step uses `goreleaser/goreleaser-action@v6`, `distribution: goreleaser`, `version: "~> v2"`, and `args: check`. It sets no `env` and no `GITHUB_TOKEN`. The verify job stays `permissions: contents: read`. `release.yml` still has `args: release --clean` and is still the only workflow that passes `GITHUB_TOKEN`. Archive ids stay `roam` and `roam-runner`.

`goreleaser check` in v2.20.6 loads `.goreleaser.yaml` and runs the defaults pipe. The `scm releases` defaulter reads `git ls-remote --get-url`. With no remote that exits 1 (`no remote configured to list refs from`). It does not publish, and it does not inspect a dirty or shallow worktree. A clone with `origin`, including a shallow clone whose origin URL is `https://github.com/AliSaleemHasan/roam.git`, printed `1 configuration file(s) validated`. CI's `actions/checkout@v4` provides that remote. No MUST-FIX was applied.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Security — the check step uses a floating action tag and a floating GoReleaser constraint
- File: `.github/workflows/ci.yml:62`
- Smell: The new step uses `goreleaser/goreleaser-action@v6` and `version: "~> v2"`, the same coordinates as `.github/workflows/release.yml:42`. A movable tag can run a different action than the one reviewed. The step does not set `GITHUB_TOKEN`. The job is `contents: read`, so this step cannot publish. No token or key is committed. The recipe does not interpolate event text. The issue text requires these coordinates.
- Change: Not applied. Pinning the action to a commit SHA would still match the test's `goreleaser/goreleaser-action` substring, but it would depart from the issue and from `release.yml`. It is not an injection, a secret in source, or a missing authz check on a write path.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — the check step repeats the release action header
- File: `.github/workflows/ci.yml:61`
- Smell: `uses`, `distribution`, and `version` are copied from the release step. The copies are three lines of glue, not a second authz or archive policy. The steps are not the same command: CI is `args: check` with no token, and release is `args: release --clean` with `GITHUB_TOKEN`.
- Change: Not applied. A shared workflow would have to keep that split, and it would edit `release.yml`, which this issue leaves on `args: release --clean`.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:/tmp/goreleaser-bin:$PATH" go test -count=1 ./cmd/roam-runner/ -run 'TestGoreleaserCheckTarget|TestMakefileBuildRunner|TestGoreleaserRoamRunner|TestGoreleaserRoamBuild'`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam-runner  0.005s
```

`make -n goreleaser-check` printed `goreleaser check`.

`goreleaser check` (GoReleaser v2.20.6) in this worktree, which has no git remote, exited 1 with `scm releases: no remote configured to list refs from`. A temporary clone whose `origin` pointed at this worktree exited 0 and printed `1 configuration file(s) validated`. A shallow clone whose origin URL was `https://github.com/AliSaleemHasan/roam.git` also exited 0 with that line. Both temporary clones were deleted. No production file was edited. No test file was staged.

## Follow-ups
No follow-up needs a new plan. An action SHA pin is a local edit in `ci.yml` when someone asks for the nice-to-have. No public API renames.

- Do not set `GITHUB_TOKEN` on the CI check step. The tag release job stays the only step that uses it.
- Do not change `.github/workflows/release.yml` off `args: release --clean`.
- Do not merge the `roam` and `roam-runner` archives, and do not add the `embedweb` tag to the `roam-runner` build.
- Do not commit a git remote. This worktree has none, and `goreleaser check` exits 1 here for that reason.
