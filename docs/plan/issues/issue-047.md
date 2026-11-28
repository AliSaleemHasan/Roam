---
id: issue-047
title: Allow non-Secure device cookie in --lan HTTP mode and update pairing copy
parent: null
branch: issue/issue-047
deps: []
source_tasks: [task-022]
domain: api
---

# issue-047: Allow non-Secure device cookie in --lan HTTP mode and update pairing copy

## Intent

`internal/auth/pairing.go` unconditionally sets `Secure: true` on the `roam_device` cookie. When running `roam up --lan --bind-lan` over plain HTTP (`http://<lan-ip>:<port>`), browsers refuse to store or send a `Secure` cookie, so `POST /api/v1/pair` burns the single-use token and the immediate `GET /api/v1/me` fails with `401 Unauthorized`.

Keep `Secure: true` as the strict default for all Tailscale/HTTPS listeners, allow opting out only for dev-only `--lan` HTTP listeners, and update the empty-code error copy to reference `/pair/<token>`.

## Inputs

- `docs/plan/pair-fix-plan.md`
- `internal/auth/pairing.go`
- `internal/auth/middleware_test.go`
- `cmd/roam/up.go`
- `cmd/roam/up_lan_test.go`

## Deliverables

- Add `InsecureCookie bool` (default `false`) to `auth.PairingConfig` in `internal/auth/pairing.go` and set `Secure: !s.insecureCookie` on `http.SetCookie` in `HandlePair` (preserving `HttpOnly: true` and `SameSite: http.SameSiteStrictMode`).
- Pass `InsecureCookie: opts.lan` when creating `auth.PairingService` in `cmd/roam/up.go`.
- Update the empty-code `401` message in `internal/auth/pairing.go` to reference `/pair/` (matching `issue-046`).
- Add unit tests in `internal/auth/middleware_test.go` proving default `PairingService` emits `Secure: true` and `InsecureCookie: true` omits `Secure` while keeping `HttpOnly` and `SameSite=Strict`.

## Acceptance Criteria

- [ ] Default `auth.NewPairingService` sets `Secure: true`, `HttpOnly: true`, `SameSite=Strict` on `POST /api/v1/pair`.
- [ ] `auth.NewPairingService(auth.PairingConfig{Store: st, InsecureCookie: true})` omits `Secure` while preserving `HttpOnly: true` and `SameSite=Strict`.
- [ ] `cmd/roam/up.go` passes `InsecureCookie: opts.lan` so `--lan` HTTP listeners work with browser cookie jars while non-LAN HTTPS listeners remain `Secure: true`.
- [ ] Empty-code error text references `/pair/` instead of only `/pair?code=`.
- [ ] `go test -race ./internal/auth ./cmd/roam` passes.
