# Session agent and model dropdowns — implementation plan

## 1. Executive summary and problem statement

A person starting a session on the phone can type any agent id and any model id. The form also offers every configured provider's models under an agent that does not provide them. The session then stores that pair. Configured agents and providers already declare the ids that can run, and providers already declare `models`. This slice makes Agent and Model dropdowns of those configured values, and the server rejects a model the chosen agent does not provide.

- Do not add a second catalog beside `agents.yaml` and `providers.yaml`.
- Do not mount the handoff dialog. It already uses selects. This slice only stops create and handoff from accepting a model outside the configured list.
- Do not change how a provider key is resolved or how ACP and PTY processes start.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Agent is a dropdown of configured agents and provider-only ids | yes | — | Typed ids are the reported failure |
| Model is a dropdown of the models that selected entry provides | yes | — | Another provider's models are not that agent's models |
| No text input for either field, including while capabilities are empty | yes | — | A fallback field is still arbitrary input |
| Create and handoff reject a model outside the configured list | yes | — | A crafted request must not bypass the dropdown |
| Agents may list `models` in `agents.yaml` | yes | — | That is how an agent provides models |
| Discovering live model ids from a running CLI | no | yes | The file and the capabilities payload are the catalog |
| A new handoff screen | no | no | The dialog already exists and is not the bug |

## 3. System architecture

The phone reads `GET /api/v1/capabilities`. That payload is built from the same agent and provider specs the daemon loaded. The session form builds its two selects from that payload. `POST /api/v1/sessions` and `POST /api/v1/sessions/{id}/handoff` check the same catalog before the session engine starts or switches a provider.

```mermaid
flowchart LR
  yaml[agents.yaml and providers.yaml]
  cap[GET /api/v1/capabilities]
  form[Session form selects]
  api[Create and handoff]
  engine[Session engine]
  yaml --> cap
  cap --> form
  form --> api
  api --> engine
```

Trust boundary: the browser is untrusted. The daemon is the authority for which agent ids and model ids exist. The YAML files stay on the machine. No new host and no new store.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Catalog | Existing `AgentSpec` and `ProviderSpec` | A new models table | The files already loaded at `roam up` are the source of truth |
| Agent models | Optional `models` on `AgentSpec` | Require every agent id to match a provider id | An ACP agent is not an OpenAI provider, and it still needs a declared list |
| Same id | Agent `models` win; otherwise the provider with that id | Always union every provider | The user asked for the models that agent provides |
| Provider-only id | Remains a session agent option | Hide providers from the Agent dropdown | The engine already starts a session with a provider id |
| Control | HTML `select` | A combobox that still allows custom text | A custom value is the bug |
| Rejection | HTTP 400 problem+json before the engine | Engine-only `ErrProviderNotFound` | The engine does not know which model strings an agent listed |

## 5. Data models

`AgentSpec` gains `models`, a list of strings, optional in YAML. `ProviderSpec.models` stays as it is. Nothing is written to SQLite beyond the `agent_id` and `model_id` the session already stores. No migration.

```mermaid
erDiagram
  AGENT {
    string id
    string protocol
    string models
  }
  PROVIDER {
    string id
    string models
  }
  SESSION {
    string agent_id
    string model_id
  }
  AGENT ||--o{ SESSION : "agent_id"
  PROVIDER ||--o{ SESSION : "same id when no agent"
```

Hot read is the capabilities payload, once per page load, already uncached beyond the existing client fetch. No new index and no pagination. The resolved model list is computed in memory from the specs mounted on the handler.

Resolution for a configured id:

- If an agent with that id lists one or more models, those are its models.
- If that agent lists none and a provider has the same id, the provider's models are its models.
- If only a provider has that id, the provider's models are its models.
- Otherwise a configured agent provides no models.

An id in neither list is not configured. Create and handoff leave that id to the existing engine check.

## 6. API and event contracts

`GET /api/v1/capabilities` stays owner-authenticated. Each `agents[]` object gains `models`, always a JSON array, possibly empty. Provider objects are unchanged. `models` on an agent is the resolved list above, copied so the handler does not mutate the loaded spec.

`POST /api/v1/sessions` body stays `project_id`, `agent_id`, `model_id`, optional `use_worktree`, optional `initial_prompt`. When `agent_id` is configured and `model_id` is not in its resolved list, the response is 400 problem+json (`BAD_REQUEST`) and the engine does not start. The detail says the model is not one that agent provides. An unconfigured `agent_id` is unchanged: the engine still returns its provider-not-found error.

`POST /api/v1/sessions/{id}/handoff` uses the same rule for `target_agent_id` and `target_model_id`. A rejected handoff does not switch the session.

Empty `project_id`, `agent_id`, or `model_id` stays the existing required-field 400. No new idempotency key. Create is still one new session per call.

## 7. Errors and resilience

Capabilities load failure: the form shows disabled selects and does not submit. It does not show text fields. A configured agent with an empty model list shows a disabled model select and the text "This agent has no models." No agents at all: "No agents configured." Submit stays disabled in both cases.

A 400 from create or handoff is shown as the problem `detail`, which the form already does for create. No retry loop. The engine is not called for a rejected model, so a bad id does not start a process. Timeouts and resume behavior are unchanged.

## 8. Testing

- Config load: `agents.yaml` `models` round-trips, and an unknown field is still rejected.
- Capabilities: an agent with `models`, an agent that inherits a same-id provider's models, and an agent with none encode `models` as an array.
- Create and handoff: a configured id rejects a model outside the list and accepts a model in the list. The existing handler fixture's unconfigured engine ids `agt` and `agt-target` stay on the engine path.
- UI: the session form has a select named Agent and a select named Model, no text box for either, and the model options change with the agent. A model that belongs only to another provider is not an option.
- Not in this slice: browser discovery of models, and a new handoff screen.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Expose models for each configured agent | — | YAML field and capabilities `agents[].models` |
| task-002 | Reject a model the agent does not provide | task-001 | Create and handoff, before the engine |
| task-003 | Use dropdowns on the session form | task-001 | Selects only; provider-only ids included |

## 10. Security and compliance

The threat in scope is a paired device submitting an agent or model the operator did not configure. Rejection happens on the daemon after the existing owner check. No new secret, no model list in logs beyond the existing request handling, and no PII. YAML still holds names, not API keys.

Out of scope: a device that is already the owner starting a configured model, and an unconfigured test double the engine was given directly.

## 11. Rollout and operations

No flag, no migration, and no new process. `roam up` loads the same files. An existing `agents.yaml` without `models` still loads. Those agents provide no models unless a provider shares their id, and the form will not start them until a list exists. Rollback is reverting the merge on `merge/progress-till-now`. Do not merge to `main`.
