# Code elevation — roam-runner release

- Date: 2026-12-12
- Mode: auto-apply
- Scope: `Makefile` `build-runner` target; `.goreleaser.yaml` `roam` and `roam-runner` builds and archives

## Summary
Reviewed the local runner target and the two GoReleaser builds and archives against all 13 dimensions. Liskov and interface segregation do not apply: these files declare a recipe and a build matrix, not types. Dependency inversion does not apply: the YAML is the release adapter, and `cmd/roam-runner/release_test.go` already parses it. Cyclomatic complexity and error encapsulation do not apply: there is no branch that swallows a failure. The performance checklist (N+1 queries, unbounded lists, `SELECT *`, transactions across IO, uncached navigation fetches, `ScrollView` maps, cache `KEYS`) does not apply to a Makefile target or a release config.

`build-runner` is one recipe, `CGO_ENABLED=0 $(GO) build -o bin/roam-runner ./cmd/roam-runner`, and it is listed in `.PHONY`. It does not use `-tags embedweb`. The `roam` build still has `main: ./cmd/roam`, `binary: roam`, and `tags: [embedweb]`. The `roam-runner` build points at `./cmd/roam-runner`, sets `CGO_ENABLED=0`, and repeats the same `goos`, `goarch`, and `windows/arm64` ignore list. Each archive sets `ids` to its own build, so the default "include every build" behavior does not pack both binaries together. The runner archive name starts with `roam-runner_`, so it does not overwrite `roam_` archives. No secrets, tokens, or command interpolation of untrusted input. `go list -deps ./cmd/roam-runner` does not include `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui`.

GoReleaser v2.20.6 (`goreleaser check`, the release the `~> v2` action resolves to) accepted the file. `archives.ids` is the field since v2.8; `builds` is the deprecated name. A linux/amd64 snapshot wrote `roam_0.0.0-SNAPSHOT-c5c422b_linux_amd64.tar.gz` containing only `roam`, and `roam-runner_0.0.0-SNAPSHOT-c5c422b_linux_amd64.tar.gz` containing only `roam-runner`. No MUST-FIX was applied.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Naming — release binaries keep the dev version
- File: `.goreleaser.yaml:39`
- Smell: The new build's `ldflags` is only `-s -w`, same as the existing `roam` build at `.goreleaser.yaml:19`. GoReleaser's default ldflags, which are used only when this list is empty, would set `-X main.version={{.Version}}`. `cmd/roam-runner` still initializes `version` to `0.1.0-dev`, so a tag build prints the same string as `make build-runner`. That does not hide a write or an authz check. The issue only requires `--version` to exit 0.
- Change: Not applied. Stamping the tag on `roam-runner` alone would make the two release binaries disagree. Stamping both would edit the `roam` ldflags a previous elevation already deferred.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the runner archive file list is the default glob
- File: `.goreleaser.yaml:60`
- Smell: GoReleaser adds `license*`, `LICENSE*`, `readme*`, `README*`, `changelog*`, and `CHANGELOG*` when `files` is unset. None of those names exist at the repo root. The snapshot archive's extra file list was empty, so the published member was only `roam-runner`. A later root README, LICENSE, or CHANGELOG would be packed in without a config change. The `ids: [roam-runner]` filter is what keeps the `roam` binary out; it does not affect those globs.
- Change: Not applied. `files: [none*]` would lock the binary-only guarantee. Nothing matches today, and the `roam` archive uses the same default.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — the local runner recipe is not the release build line
- File: `Makefile:10`
- Smell: `build-runner` does not pass `-trimpath` or `-ldflags=-s -w`. The GoReleaser build does. A binary from `make build-runner` can contain local paths and is unstripped. The release artifact does not. The issue text pins this recipe, and `make build` uses the same shape for `roam`.
- Change: Not applied. Extra flags would still satisfy the parser, but they would depart from the recipe the issue specifies.
- Status: deferred

## Tests
`go test -race ./cmd/roam-runner/ -run 'TestMakefile|TestGoreleaser'`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam-runner  (cached)
```

`make build-runner` then `./bin/roam-runner --version`

```
CGO_ENABLED=0 go build -o bin/roam-runner ./cmd/roam-runner
roam-runner 0.1.0-dev
```

`go list -deps ./cmd/roam-runner` printed no `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui` lines.

`goreleaser check` with GoReleaser 2.20.6 reported `1 configuration file(s) validated`. The worktree has no git remote, so the same check without a temporary `origin` stops on `git ls-remote` (`no remote configured to list refs from`). That is the checkout, not the YAML. The release workflow runs on GitHub, which has `origin`.

`goreleaser release --snapshot --clean` against a copy of this config limited to `linux/amd64` produced two archives. `tar -tzf` showed `roam` in the roam archive and `roam-runner` in the runner archive. No production file was edited. No test file was staged. The snapshot used a throwaway `internal/webui/dist` so the existing `embedweb` roam build could compile; that directory was removed afterward.

## Follow-ups
No follow-up needs a new plan. Version stamping and an explicit `files` glob are local edits in `.goreleaser.yaml` when someone asks for the nice-to-haves.

- Do not add the `embedweb` tag to the `roam-runner` build. The tag stays on the `roam` build.
- Do not remove `ids` from the `roam` archive. With two builds, an empty id list includes every binary.
- Do not point the `roam` build at `./cmd/roam-runner` or merge the two archives.
- No public API renames.
