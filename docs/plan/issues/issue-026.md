---
id: issue-026
title: Build chi REST router, RFC 9457 errors, and Idempotency-Key middleware
parent: null
branch: issue/issue-026
deps: [issue-014, issue-016, issue-025]
source_tasks: [task-012]
domain: api
---

# issue-026: Build chi REST router, RFC 9457 errors, and Idempotency-Key middleware

## Intent
Assemble the core `chi` HTTP router mounting zero-trust auth middleware, body size limits, standardized RFC 9457 `application/problem+json` error responses, `/healthz`, and `Idempotency-Key` deduplication.

## Inputs
- `issue-014` (`internal/discovery/`), `issue-016` (`internal/auth/`), `issue-025` (`internal/session/`)

## Outputs
- `internal/server/router.go`, `internal/server/problem.go`, `internal/server/idempotency.go`

## Sub-tasks
1. Implement `WriteProblem(w, status, code, title, detail, reqID)` emitting strict RFC 9457 `application/problem+json` documents with request IDs.
2. Implement `IdempotencyMiddleware` reading `Idempotency-Key` on mutating `POST` routes, replaying cached status+body from `Store` on retries, and saving new responses with 24h TTL.
3. Wire `chi` middleware chain (`RequestID`, `Recoverer`, body size caps, `WhoIs`, `Cookie`, `Origin`), `GET /healthz`, and `GET /api/v1/me`.

## Acceptance criteria
- [ ] All error paths return `Content-Type: application/problem+json` with `type`, `title`, `status`, `detail`, `code`, and `request_id`.
- [ ] Replaying a `POST` with the same `Idempotency-Key` returns the exact original status and JSON without executing the handler twice.
- [ ] Oversize JSON/multipart bodies fail fast with `413` RFC 9457 problem response.

## Test strategy
`httptest` contract tests in `internal/server/router_test.go` covering RFC 9457 formatting, idempotency replay, body caps, and auth chain order.
