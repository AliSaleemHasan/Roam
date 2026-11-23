---
id: issue-016
title: Implement WhoIs middleware, 5-min QR pairing, cookies, and Origin guard
parent: issue-015
branch: issue/issue-015
deps: [issue-015]
source_tasks: [task-007]
domain: api
---

# issue-016: Implement WhoIs middleware, 5-min QR pairing, cookies, and Origin guard

## Intent
Enforce the three-layer zero-trust HTTP/WS security boundary: per-request `WhoIs` owner lock, rate-limited 5-minute single-use QR pairing issuing `HttpOnly; Secure; SameSite=Strict` cookies, and strict `Origin` checks.

## Inputs
- `issue-015` (`internal/transport/`)
- `issue-005` (`internal/store/auth.go`)

## Outputs
- `internal/auth/middleware.go`, `internal/auth/pairing.go`

## Sub-tasks
1. Implement `WhoIsMiddleware` checking `WhoIs(ctx, r.RemoteAddr)` on every request and returning `403` for non-owner users, shared nodes, or tagged nodes.
2. Implement `PairingService` generating 32-byte `crypto/rand` tokens (5-min TTL, SHA-256 stored), atomic single-use `POST /api/v1/pair` (rate-limited 5 req/min), and `HttpOnly; Secure; SameSite=Strict` 30d device cookie issuance + verification middleware.
3. Implement `OriginMiddleware` enforcing exact `Origin` host match on all mutating REST routes (`POST`/`PATCH`/`DELETE`) and WebSocket upgrades (`403` on mismatch).

## Acceptance criteria
- [ ] Non-owner, tagged, or shared Tailnet callers receive `403` before reaching any handler.
- [ ] Reusing a burned or expired QR token returns `401`, and > 5 `/pair` requests/minute returns `429`.
- [ ] Revoked device cookies fail authentication immediately (`401`).
- [ ] Cross-origin `POST` or WS upgrade requests fail with `403`.

## Test strategy
`net/http/httptest` security test suite in `internal/auth/middleware_test.go` covering every rejection path and happy path.
