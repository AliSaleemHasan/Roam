---
id: issue-044
title: Make roam up errors name the next action
parent: null
branch: issue/issue-044
deps: []
source_tasks: [task-001]
domain: api
---

# issue-044: Make roam up errors name the next action

## Intent

A person who runs `roam up` and hits a failure should see the failure and one next action. The two reported cases are an owner lookup with no remote address, and a listen address of `:443` that has no host. The same rule covers the other `roam up` flag and listener errors, and the upstream Tailscale HTTPS sentence.

## Inputs

- `docs/research/roam-up-error-guidance.md`
- `cmd/roam/up.go`
- `internal/transport/owner.go`
- `internal/transport/tsnet.go`

## Outputs

- User-visible `roam up` errors that include a next action.
- No change to who may connect, and no new secret in the message.

## Sub-tasks

1. Add tests that lock the next-action text for the owner lookup, the empty listen host, the HTTPS admin sentence, and the LAN flag errors.
2. Change the returned errors so those tests pass, keeping the phrase `--bind-lan requires --lan`.
3. Wrap a recognized Let's Encrypt duplicate-certificate failure with a wait instruction, and leave unknown errors free of guessed hostnames.

## Acceptance criteria

- [ ] The owner-lookup error includes `--owner` and says the value is the Tailscale login, not the machine name.
- [ ] The `:443` empty-host error includes `roam up --lan --bind-lan` and says the listener is inside the tailnet.
- [ ] An upstream `you must enable HTTPS in the admin panel` error includes `MagicDNS` and `HTTPS Certificates`.
- [ ] `--bind-lan` without `--lan` still contains `--bind-lan requires --lan`.

## Test strategy

Add `cmd/roam/up_errors_test.go`. Do not edit existing tests. No live tailnet and no live certificate request. Run `go test` on `./cmd/roam/` for the new cases and the existing `--bind-lan requires --lan` case.
