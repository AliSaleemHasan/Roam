---
id: issue-117
title: Expire a permission when the process is gone
parent: issue-114
branch: issue/issue-114
deps: [issue-116]
source_tasks: [task-004]
domain: api
---

# issue-117: Expire a permission when the process is gone

## Intent

A permission card for a session the process is not holding resolves as `session: not found`. The session row is still there. The card should say the permission expired and should not call the agent.

## Inputs

- `ResolvePermission` returns `ErrSessionNotFound` when the map has no entry, after it has loaded the prompt row.
- `permission_prompts.status` is unconstrained text. Pending prompts are the ones the card shows.
- A live `waiting_permission` session still has a provider to receive the decision.
- Issue 114 does not start a provider just to answer an old card.

## Outputs

- When the session row exists and the process is not holding it, the prompt status becomes `expired`.
- The response is 409 `CONFLICT` with detail `This permission expired. Send a message to continue.`
- The provider `RespondPermission` is not called.
- A live waiting session still delivers allow or deny once. An unknown session id with no prompt stays the current not-found error. No migration.

## Sub-tasks

1. Mark a pending prompt `expired` when the session row exists and the map does not hold it.
2. Return the expired sentence and skip the provider.
3. Keep the live waiting path on the provider.

## Acceptance criteria

- [ ] Resolve on a stored row and a fresh engine returns 409 with `This permission expired. Send a message to continue.` and status `expired`. Evidence: `go test ./internal/session/ ./internal/server/ -count=1`.
- [ ] The provider is not called on that path. Evidence: the same test.
- [ ] A live waiting session still receives the decision once. Evidence: the same test, and the existing live permission test is not edited.
- [ ] A second resolve of an expired prompt does not call the provider. Session list order and websocket replay are unchanged.

## Test strategy

New test file only. Fixture: a pending prompt row, a session row, and a fresh engine. Proof is `go test` output. Do not edit existing tests. `PermissionCard` already posts this route and shows `detail`.
