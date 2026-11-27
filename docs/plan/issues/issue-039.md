---
id: issue-039
title: Add E2E journey tests for handoff recovery, WS replay, and security
parent: issue-038
branch: issue/issue-038
deps: [issue-035, issue-038]
source_tasks: [task-017]
domain: test
---

# issue-039: Add E2E journey tests for handoff recovery, WS replay, and security

## Intent
Lock end-to-end correctness of Roam's core value propositions and zero-trust security guarantees using the real compiled daemon, `testdata/fake-agent`, a mock OpenAI server, and real temporary Git repos.

## Inputs
- `issue-038` (`testdata/fake-agent/main.go`), `issue-035` (`cmd/roam/`)

## Outputs
- `test/e2e/journey_handoff_test.go`, `test/e2e/security_test.go`

## Sub-tasks
1. Implement Journey 1: boot daemon -> pair via QR -> start `fake-agent` session in isolated worktree -> approve native permission -> hit simulated `TOKEN_LIMIT` mid-edit (tracked + untracked files) -> call `POST /handoff` to mock OpenAI server -> verify edit completes without touching main repo checkout.
2. Implement WS disconnect/reconnect test verifying `after=<last_event_id>` replays every missed event with zero gaps or duplicates.
3. Implement end-to-end security test verifying `WhoIs` `403` rejection, burned QR `401`, `/pair` `429` rate limit, cross-origin `403` on REST+WS, and zero secrets in logs or API responses.

## Acceptance criteria
- [ ] Full E2E suite passes under `go test -race ./test/e2e/...` with $0 cost and zero internet access.
- [ ] Main repo working tree remains 100% unmodified while parallel worktree handoff completes.
- [ ] All security negative cases return expected `401`/`403`/`429` RFC 9457 responses.

## Test strategy
Run `go test -race ./test/e2e/...` verifying deterministic pass across repeated runs (`-count=2`).
