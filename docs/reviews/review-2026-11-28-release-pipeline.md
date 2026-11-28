# Code elevation — release pipeline

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `.github/workflows/ci.yml`, `.github/workflows/site.yml`, `.github/workflows/release.yml`, `.goreleaser.yaml`

## Summary
Reviewed the push/PR verify workflow, the static site deploy, the tag release workflow, and the GoReleaser config against all 13 dimensions. Liskov and interface segregation do not apply: these files declare jobs and a build matrix, not types. Dependency inversion does not apply: the YAML is the adapter, and `test/release` already parses it. The performance checklist (N+1 queries, unbounded lists, `SELECT *`, transactions across IO, uncached navigation fetches, `ScrollView` maps, cache `KEYS`) does not apply to workflow config. No comments, secrets, or command interpolation of event fields. The dominant risk is operational, not a defect: release binaries stay stamped `0.1.0-dev`, and the site job holds a contents-write token for the whole job. Neither breaks the required CGO-free matrix, the `embedweb` tag, the five platforms, or the SHA-256 checksum. No MUST-FIX was applied.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Naming — release binaries keep the dev version
- File: `.goreleaser.yaml:18`
- Smell: `ldflags` is only `-s -w`. GoReleaser's default ldflags, which are used only when this list is empty, would set `-X main.version={{.Version}}`. `cmd/roam` still initializes `version` to `0.1.0-dev`, so a tag build reports the same string as a local dev build. That does not hide a write or an authz check.
- Change: Not applied. Stamping the tag is a one-line ldflags addition, outside the must-fix bar, and local `roam version` is specified as `0.1.0-dev`.
- Status: deferred

### [NICE-TO-HAVE] Security — contents write lasts for the whole site and release jobs
- File: `.github/workflows/site.yml:14`
- Smell: `site.yml` and `release.yml` set `permissions: contents: write` for every step. `actions/checkout` persists that token, then `npm ci` and floating tags (`peaceiris/actions-gh-pages@v4`, `goreleaser/goreleaser-action@v6` with `version: "~> v2"`) run. Triggers are `main` path pushes, published releases, and `v*` tags, so the write is the deploy itself. No token or key is committed. CI is `contents: read` and its `run` scripts do not interpolate event text.
- Change: Not applied. Pinning actions to SHAs and setting `persist-credentials: false` would narrow the window. It is not a missing authz check, an injection, or a secret in source. The SHA-256 checksum and `CGO_ENABLED=0` stay as they are.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — overlapping runs have no concurrency group
- File: `.github/workflows/ci.yml:4`
- Smell: CI triggers on every `push` and every `pull_request`, so a same-repo PR runs the job twice. `site.yml` can publish `gh-pages` from a release and from a `site/**` push on `main` with no `concurrency` group, so two publishes can race. Neither path swallows a step failure. GitHub Actions runs `bash -e -o pipefail` on `run` blocks, including the PWA copy in `release.yml`.
- Change: Not applied. A concurrency group and a `push` branch filter would only cut duplicate runs.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./test/release/`

`ok github.com/AliSaleemHasan/roam/test/release 0.004s`

No production file was edited. The test still requires `CGO_ENABLED=0`, `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, the `embedweb` tag, a SHA-256 checksum, `go vet`, `go test -race`, the web Vitest and typecheck, the site build, and a site deploy on a release plus `main` changes under `site/`, with no hardcoded secret. No test file was staged.

## Follow-ups
No follow-up needs a new plan. Version stamping, action SHA pins, and a site deploy concurrency group are local edits in these four files when someone asks for the nice-to-haves. No public API renames.
