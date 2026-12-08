---
id: issue-116
title: Switch model on a stored session
parent: issue-114
branch: issue/issue-114
deps: [issue-115]
source_tasks: [task-003]
domain: api
---

# issue-116: Switch model on a stored session

## Intent

Switch Model posts `POST /api/v1/sessions/{id}/handoff`. For a stored row the process is not holding, that call returns `session: invalid state transition` because `Handoff` refuses a missing map entry. It should attach the row and switch the agent.

## Inputs

- Issue 114 attaches a stored row as paused and can start the target provider.
- `Handoff` requires an in-memory `paused_resumable` session and a stored status of `paused_resumable`.
- The request body stays target agent, target model, and note. Pairing auth is unchanged.
- A live `running` session is refused today. That refusal stays.

## Outputs

- Handoff of a stored row that is not in the map attaches it, compiles the existing brief, and returns 202 with the target agent running in the same work directory. The target starts new. The previous native id is not loaded into it.
- A live `running` session still returns 409 `session: invalid state transition`.
- Unknown session id stays 404 `session: not found`.
- Unknown target agent returns 400 `The agent "<id>" is not connected. Connect it, or switch model.`

## Sub-tasks

1. Attach a detached row before the handoff brief is compiled.
2. Leave the live running refusal in place.
3. Use the connect sentence when the target agent is not in the catalog.

## Acceptance criteria

- [ ] Handoff of a stored paused row on a fresh engine returns 202 and the target provider receives the brief. Evidence: `go test ./internal/session/ ./internal/server/ -count=1`.
- [ ] A `completed` stored row can be switched the same way. Evidence: the same test.
- [ ] A live `running` session still returns 409 `session: invalid state transition`. Evidence: the same test.
- [ ] Unknown id stays 404. Unknown target agent returns the connect sentence. The existing live paused handoff test is not edited. Session list order is unchanged.

## Test strategy

New test file only. Fixture: a store row, a fresh engine, two fake providers. Proof is `go test` output. Do not edit existing tests. The Switch Model button already posts this route.
