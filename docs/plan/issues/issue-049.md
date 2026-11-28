---
id: issue-049
title: Rebuild embedded PWA and add full cookie-jar pairing E2E tests
parent: null
branch: issue/issue-049
deps: [issue-047, issue-048]
source_tasks: [task-024]
domain: test
---

# issue-049: Rebuild embedded PWA and add full cookie-jar pairing E2E tests

## Intent

`internal/webui/dist` was last built before `issue-045` added `/pair/<token>` path parsing and before `issue-048` fixed `paired_at` parsing, so `bin/roam` served stale assets that could not read the path token printed by `issue-046`.

Rebuild the embedded PWA bundle (`make build-pwa`) and add an end-to-end test that exercises the real `roam up --lan --bind-lan` server with a standard `net/http/cookiejar.Jar` over plain HTTP to prove scanning/opening the printed `/pair/<token>` URL pairs the device and authenticates subsequent `/api/v1/me` calls.

## Inputs

- `docs/plan/pair-fix-plan.md`
- `Makefile`
- `cmd/roam/up.go`
- `internal/webui/dist`

## Deliverables

- Run `make build-pwa` so `web/dist`, `internal/webui/dist`, and `bin/roam` all embed the updated PWA bundle containing `readPairPath` and numeric `paired_at` support.
- Add `cmd/roam/pair_e2e_test.go` that starts `serveUp` with `lan: true, bindLAN: true`, captures the printed `/pair/<token>` URL, verifies `GET /pair/<token>` returns the embedded HTML, sends `POST /api/v1/pair` using a real `net/http/cookiejar.Jar`, verifies `GET /api/v1/me` succeeds with `200 OK` using the stored cookie, and verifies a replay of the same token returns `401`.
- Verify `internal/webui/dist` does not lag behind `web/src` (and `verify-roam` UI E2E passes against the rebuilt bundle).

## Acceptance Criteria

- [ ] `make build-pwa` succeeds and updates `internal/webui/dist` and `bin/roam`.
- [ ] `cmd/roam/pair_e2e_test.go` passes `POST /api/v1/pair` -> `http.CookieJar` -> `GET /api/v1/me` (`200 OK`) over plain HTTP `--lan --bind-lan`, and confirms replay returns `401`.
- [ ] `go test -race -tags embedweb ./cmd/roam ./internal/auth ./internal/server ./internal/webui` passes.
- [ ] `npm --prefix web test` passes.
