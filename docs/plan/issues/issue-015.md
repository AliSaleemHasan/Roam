---
id: issue-015
title: Configure tsnet WireGuard TLS listener, owner bootstrap, and --lan flag
parent: null
branch: issue/issue-015
deps: [issue-005, issue-007]
source_tasks: [task-007]
domain: infra
---

# issue-015: Configure tsnet WireGuard TLS listener, owner bootstrap, and --lan flag

## Intent
Provide the zero-exposure network transport using embedded Tailscale (`tsnet`) with auto Let's Encrypt HTTPS (`ListenTLS :443`), Funnel hard-disabled, first-run `owner_login` locking, and an explicit dev-only `--lan` listener.

## Inputs
- `docs/plan/plan.md` §3, §10
- `issue-005` (`internal/store/`), `issue-007` (`internal/config/`)

## Outputs
- `internal/transport/tsnet.go`, `internal/transport/lan.go`

## Sub-tasks
1. Implement `TSNetTransport` initializing `tsnet.Server` under `~/.roam/tsnet`, exposing `ListenTLS("tcp", ":443")`, verifying Funnel is disabled, and extracting `LocalClient` for `WhoIs`.
2. Implement first-run `owner_login` bootstrap: record the authenticated Tailnet owner (or explicit `--owner` CLI override) into `daemon_meta` once and keep it immutable remotely.
3. Implement explicit dev-only `--lan` listener binding loopback/LAN with a prominent startup security warning and explicit dev-mode marker.

## Acceptance criteria
- [ ] Default mode never binds `0.0.0.0` and never enables Tailscale Funnel.
- [ ] First startup persists `owner_login` in `daemon_meta`; subsequent startups enforce that locked owner.
- [ ] `--lan` mode starts cleanly on an ephemeral port (`127.0.0.1:0`) for local dev and automated tests with warning logged.

## Test strategy
Unit tests in `internal/transport/` with mocked `WhoIs` client verifying owner bootstrap/immutability and `--lan` listener lifecycle.
