---
id: issue-063
title: Reject a session model the agent does not provide
parent: null
branch: issue/issue-063
deps: [issue-062]
source_tasks: [task-002]
domain: api
---

# issue-063: Reject a session model the agent does not provide

## Intent

`POST /api/v1/sessions` and `POST /api/v1/sessions/{id}/handoff` accept any model string for a known engine provider. After the capabilities catalog exists, a configured agent or provider must reject a model that is not in its resolved list, before the engine starts or switches a process.

## Inputs

- The resolved-list function from issue-062
- `internal/server/handlers_sessions.go` `createSession` and the handoff handler
- `internal/server/handlers_test.go` fixture, read-only during the test phase
- Existing problem+json writer `writeBadRequest`

## Outputs

- When `agent_id` or `target_agent_id` is a configured agent or provider, and the model is not in the resolved list, the response is 400 `BAD_REQUEST` problem+json. The detail says the model is not one that agent provides. The engine is not called.
- A configured entry whose resolved list is empty rejects every model the same way.
- An id that is not in the configured agents or providers is unchanged. The engine still applies its own provider check. The handler fixture ids `agt` and `agt-target` are unconfigured test doubles and must keep their current success path.

## Sub-tasks

1. Call the issue-062 resolver from create and from handoff. Do not copy the resolution rule.
2. Add a new test file that configures an agent with two models, accepts one of them, and rejects the other plus an empty list.
3. Cover handoff with the same pair of outcomes. Leave `handlers_test.go` unmodified.

## Acceptance criteria

- [ ] Create with a configured agent and a model in its resolved list still returns 201.
- [ ] Create with a model outside that list, or with an empty resolved list, returns 400 and does not start the engine.
- [ ] Handoff accepts a listed target model and returns 400 for an unlisted one without switching the session.
- [ ] Existing `checkCreateSession` and `checkHandoff` still pass without edits to `handlers_test.go`.

## Test strategy

New file `internal/server/session_model_catalog_test.go`. Run `go test ./internal/server/`. The test phase adds no production code.
