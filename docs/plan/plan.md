# Roam — Green suite and GoReleaser check

## 1. Executive summary and problem statement

`make test` fails three end-to-end tests because they still wait for a printed pairing URL that `roam up` no longer prints. `goreleaser check` was not part of the last validation, and on this checkout it exits 1 until a git remote exists. This slice deletes the tests that fail only because that removed print is gone, and it makes `goreleaser check` a real Make and CI command that passes on a checkout with a remote.

Non-goals:

- Do not rewrite the handoff, websocket-replay, or security journeys onto `/pair/<token>`.
- Do not remove `?code=` pairing. The phone page still accepts it.
- Do not edit a test that already passes, including `cmd/roam-runner/release_test.go`, `cmd/roam/up_test.go`, `cmd/roam/up_lan_test.go`, `cmd/roam/startup_ux_test.go`, and `web/src/pages/PairPage.test.tsx`.
- Do not change archive ids, the `embedweb` tag, or the tag-triggered release job.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Delete the three `test/e2e` Go tests that wait for the removed `/pair?code=` print | Yes | — | They fail before any later assertion, and the print they require is gone |
| `make test` (`go test ./...`) exits 0 | Yes | — | That is the suite the release issue already requires |
| `make goreleaser-check` runs `goreleaser check` and exits 0 when the checkout has a git remote | Yes | — | The config is already valid; the command was skipped |
| CI runs the same `goreleaser check` | Yes | — | The release workflow already uses GoReleaser v2 |
| New end-to-end journeys for handoff, replay, and security on `/pair/<token>` | No | Later | This slice only removes tests of a deleted print |
| Publishing a GitHub release | No | Later | `release.yml` already releases on `v*` tags |

## 3. System architecture

`roam up --lan` prints `http://127.0.0.1:<port>/pair/<token>` and a QR for that URL. The phone page still pairs from `/pair/<token>` and from `/pair?code=<token>`. The three Go tests in `test/e2e` never reach health, handoff, replay, or security checks because their ready-pattern is `http://127.0.0.1:<port>/pair?code=<token>`.

GoReleaser v2 reads `.goreleaser.yaml` from the repo root. `goreleaser check` validates that file. It does not build `bin/roam` or `bin/roam-runner` and it does not publish. The `roam` archive id stays `roam`. The `roam-runner` archive id stays `roam-runner`. Only the `roam` build keeps the `embedweb` tag.

```mermaid
flowchart LR
  roamUp["roam up --lan"] --> printed["GET /pair/token"]
  printed --> phone["Pair page"]
  query["GET /pair?code=token"] --> phone
  makefile["make goreleaser-check"] --> check["goreleaser check"]
  ci["CI verify job"] --> check
  check --> yaml[".goreleaser.yaml"]
```

Trust boundary: the pair URL is a local or tailnet address with a one-time token. `goreleaser check` reads the git checkout and does not receive a GitHub token. The tag release job stays the only step that uses `GITHUB_TOKEN`.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Stale journey tests | Delete `test/e2e/journey_handoff_test.go` and `test/e2e/security_test.go` | Rewrite `pairURLPattern` to `/pair/<token>` | The user required deletion when the test fails because the behavior it requires was removed |
| Release config check | `goreleaser check` via Make and CI, GoReleaser `~> v2` | Parse YAML only, as `release_test.go` already does | YAML parsing already passed. The missing proof is the real `check` command |
| Tool install | Use a `goreleaser` binary on `PATH`, or `goreleaser-action` v6 in CI | Commit the GoReleaser module into `go.mod` | The release workflow already installs GoReleaser v2 outside the roam module |

## 5. Data models

This slice stores nothing. No table, migration, index, or cache.

```mermaid
erDiagram
  CHECKOUT {
    string note "no new row"
  }
```

## 6. API and event contracts

No new HTTP route and no new event.

Printed pair URL, unchanged: `http://<host>:<port>/pair/<token>` where `<token>` is one path segment of `[A-Za-z0-9_-]+`. Auth is the token itself. The command is not idempotent across process starts because each `roam up` mints a new token.

Accepted query form, unchanged: `GET /pair?code=<token>` still posts that token. The phone page tests already lock that. This slice does not change the handler.

`goreleaser check` is a local process, not an API. Exit 0 means `.goreleaser.yaml` validated. Exit 1 with `scm releases: no remote configured to list refs from` means the checkout has no git remote. There is no request body.

## 7. Errors and resilience

`make test` currently fails in `waitReady` after 15 seconds with `roam up did not become ready`. The stdout already contains `/pair/<token>`. There is no retry. Deleting those tests removes that failure. The user still sees the printed `/pair/<token>` URL.

`goreleaser check` does not retry. On this checkout, which has no git remote, v2.20.6 exits 1 with `configuration is invalid: scm releases: no remote configured to list refs from`. A clone whose `origin` points at the repo path exits 0 and prints `1 configuration file(s) validated`. CI's `actions/checkout` provides `origin`. No circuit breaker. A failed check fails the verify job. A failed check does not publish.

## 8. Testing

Pyramid: the existing `cmd/roam` process tests lock the printed `/pair/<token>` URL. `web/src/pages/PairPage.test.tsx` locks `?code=` pairing. `cmd/roam-runner/release_test.go` locks the Makefile recipe and the archive ids. This slice adds no new product test. It removes the three red journey tests and adds a command check.

Shipped behavior: `test/e2e` no longer contains the three Go tests. Surface: `go test ./...` from the repo root, which is `make test`. Evidence: exit 0, and `test/e2e` is absent from the package list. Connected feature: printed pair URL in `cmd/roam`. Check: `go test -count=1 ./cmd/roam/ -run 'TestUpLANPrintsPairURLAndReturnsOnCancel|TestUpLANBindLANPrintsLaptopAndPhoneURLs|TestUpLANBindLANServesPhoneAndRejectsForeignOrigin'`. Connected feature: `?code=` pairing in the phone page. Check: the diff does not touch `web/`, and `web/src/pages/PairPage.test.tsx` still contains `/pair?code=`.

Shipped behavior: `goreleaser check` runs and passes when a remote exists. Surface: `make goreleaser-check` and the CI verify job. Evidence: exit 0 and the line `configuration file(s) validated`. Connected feature: the two release archives. Check: `go test -count=1 ./cmd/roam-runner/ -run 'TestMakefileBuildRunner|TestGoreleaserRoamRunner|TestGoreleaserRoamBuild'` and `make build && make build-runner`. Connected feature: the tag release. Check: `.github/workflows/release.yml` still has `args: release --clean`.

`test/e2e/real_ui_e2e_test.mjs` and `test/e2e/real_grok_and_nongit_ui_test.mjs` stay. They are not the failing Go tests.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Delete the e2e tests that require the removed pair query print | — | Remove the two Go files. Leave the `.mjs` files. Do not edit passing tests |
| task-002 | Run goreleaser check from Make and CI | — | Add the target and the CI step. Do not edit `.goreleaser.yaml` unless `check` fails on a checkout that already has a remote |

## 10. Security and compliance

In scope: the pair token remains only in the printed URL and the existing pair handler. `goreleaser check` gets no `GITHUB_TOKEN`.

Out of scope: token lifetime, device cookies, Tailscale WhoIs, and release signing. Do not print a pairing token or a GitHub token in the new Make output beyond what `goreleaser check` already prints, which is the config result.

## 11. Rollout and operations

No migration and no feature flag. Land on `merge/progress-till-now`. Rollback is reverting the two issue commits.

Local check, after GoReleaser v2 is on `PATH`:

```
make test
make goreleaser-check
```

`make goreleaser-check` needs a git remote. This checkout has none. Prove it on a clone that has `origin`, or after a remote exists. Do not add a remote as a committed file. CI checkout already has `origin`.

The proven binary is GoReleaser v2.20.6. CI uses `goreleaser/goreleaser-action@v6` with `version: "~> v2"`, matching `release.yml`.
