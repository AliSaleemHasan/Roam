---
id: issue-064
title: Pick the session agent and model from dropdowns
parent: null
branch: issue/issue-064
deps: [issue-062]
source_tasks: [task-003]
domain: ui
---

# issue-064: Pick the session agent and model from dropdowns

## Intent

`NewSessionForm` falls back to text inputs and, for an agent that is not a provider, lists every provider's models. The session Agent and Model fields must be selects of configured values. The user cannot type either id.

## Inputs

- `web/src/pages/NewSessionForm.tsx`
- `web/src/types/workspace.ts` `CapabilityAgent`
- `web/src/api/client.ts` `parseCapabilityAgent`
- `web/src/pages/HomePageWorkspace.test.tsx` fixture
- `GET /api/v1/capabilities` `agents[].models` from issue-062
- `site/providers/index.html` agent field list

## Outputs

- `CapabilityAgent.models` is `readonly string[]`. The parser defaults a missing array to empty.
- Agent options are every capabilities agent, plus every provider whose id is not already an agent. Labels stay the current agent label (`id` plus protocol when present) and the provider id.
- Model options are only that option's models: `agents[].models` for an agent, `providers[].models` for a provider-only id. Changing the agent selects the first model of the new agent, or empty when it has none.
- Both controls are `select` elements associated with the labels "Agent" and "Model". There is no text input for either, including when capabilities are null, the agent list is empty, or the model list is empty.
- Empty agents: disabled selects and the text "No agents configured." Empty models for the selected agent: disabled model select and "This agent has no models." Submit stays disabled in both cases, and while capabilities are still null.
- The providers page field list names optional `models` on an agent as the ids that agent provides.

## Sub-tasks

1. Layout: keep the three-column row. Agent and Model are selects. Empty, loading, and error use disabled selects and one short message. The prompt textarea stays.
2. Parse `agents[].models` and build the two option lists with the rule above. Do not union models across providers.
3. Accessibility: visible labels, `select` controls, keyboard selection, and the existing focus ring. The workspace test fixture must put the submitted model on the selected agent. That fixture edit is the behavior change. A new test file locks "no text input" and "another provider's model is not an option".

## Acceptance criteria

- [ ] The session form has no text box for Agent or Model.
- [ ] The model select lists only the selected agent's models, and it changes when the agent changes.
- [ ] A provider-only id is an agent option, and its models are only that provider's models.
- [ ] Submit does not run when there is no agent or the selected agent has no models.

## Test strategy

New `web/src/pages/NewSessionForm.test.tsx`. Update the capabilities fixture in `web/src/pages/HomePageWorkspace.test.tsx` so `claude-code` lists `claude-sonnet-4-5` on the agent. That existing-file edit is required because the old fixture took the model from a different provider. Run the web unit tests for those files.
