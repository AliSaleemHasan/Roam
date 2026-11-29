---
id: issue-062
title: Expose the models each configured agent provides
parent: null
branch: issue/issue-062
deps: []
source_tasks: [task-001]
domain: api
---

# issue-062: Expose the models each configured agent provides

## Intent

`agents.yaml` cannot name the models an agent provides, and `GET /api/v1/capabilities` omits them. Add an optional `models` list on `AgentSpec` and return each agent's resolved model list on the capabilities payload so the session form and the later write checks share one catalog.

## Inputs

- `internal/config/types.go` `AgentSpec`
- `internal/config/loader.go` and `loader_test.go`
- `internal/server/handlers_projects.go` `capabilityAgent` and `getCapabilities`
- `internal/server/capabilities_roots_test.go`

## Outputs

- `AgentSpec` has `models []string` `yaml:"models"`.
- A capabilities agent object includes `models`, always a JSON array. Use an empty slice when there are none, never `null`.
- Resolved list: the agent's own models when that list is non-empty; otherwise the models of the provider with the same id; otherwise empty.
- The handler copies the slice. It does not mutate the loaded spec.
- One function in `internal/server` computes that list. Create and handoff will call it in the next issue. Do not duplicate the rule.

## Sub-tasks

1. Load `models` from `agents.yaml` and keep rejecting an unknown field.
2. Return the resolved `models` array on every capabilities agent, including an agent with none and an agent that inherits a same-id provider's models.
3. Keep provider objects unchanged.

## Acceptance criteria

- [ ] An `agents.yaml` entry with `models` round-trips through the loader, and an unknown field still fails.
- [ ] `GET /api/v1/capabilities` encodes `agents[].models` as a JSON array for a listed agent, a same-id provider fallback, and an agent with no models.
- [ ] Provider `models` in that payload are unchanged.
- [ ] The resolved list lives in one server function used by capabilities.

## Test strategy

New tests in a new file for the loader round-trip and a new capabilities test file, or additional cases only if the existing file must stay read-only. Run `go test ./internal/config/ ./internal/server/`. Do not edit production code in the test phase.
