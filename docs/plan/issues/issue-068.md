---
id: issue-068
title: Add POST /api/v1/capabilities/rescan and POST /api/v1/providers
parent: issue-067
branch: issue/issue-067
deps: [issue-067]
source_tasks: [task-003]
domain: api
---

# issue-068: Add POST /api/v1/capabilities/rescan and POST /api/v1/providers

## Intent

When a user starts Ollama or LM Studio after `roam up`, or runs a model server on a custom URL, they currently have to edit YAML files or run CLI commands and restart the daemon. Adding authenticated `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` endpoints lets the web UI discover or connect providers in one tap and persist valid YAML automatically.

## Inputs

- `internal/server/handlers_projects.go` (`MountHandlers`, `APIDeps`, `LiveCatalog`) from `issue-067`
- `cmd/roam/up.go` and `cmd/roam/manage.go` (`probeProviderModels`, `validateProbeURL`, `writeValidatedYAML`)
- `internal/server/problem.go` (RFC 9457 `WriteProblem`)

## Outputs

- `POST /api/v1/capabilities/rescan`: authenticated, same-origin, idempotent endpoint that triggers a fresh discovery scan + merge + atomic YAML persist + live catalog & engine reload, returning `200 OK` with the updated `CapabilitiesResponse`.
- `POST /api/v1/providers`: authenticated, same-origin, idempotent endpoint accepting `{ id, base_url, api_key_env?, supports_audio? }`, validating inputs (rejecting invalid URLs, userinfo, and inline secrets with `400`), probing `<base_url>/models` with a `3s` timeout and `1 MiB` cap (returning `502` `PROVIDER_UNREACHABLE` with a plain-English `detail` on failure), persisting `providers.yaml`, reloading live catalog & engine, and returning `200 OK` with `{ provider, capabilities }`.
- Handler callbacks wired in `cmd/roam/up.go`.

## Sub-tasks

1. Define `RescanFunc` and `ConnectProviderFunc` hooks on `server.APIDeps` and register `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` in `MountHandlers` with RFC 9457 problem+json errors (`400 VALIDATION_ERROR`, `502 PROVIDER_UNREACHABLE`).
2. Implement both callbacks in `cmd/roam/` reusing shared probe validation, atomic YAML writing, `LiveCatalog.Update`, and `SessionEngine.SetProviders`.
3. Add contract tests in `internal/server/` covering auth/origin enforcement, valid rescan, valid provider connect, invalid URL/inline-secret rejection (`400`), and unreachable server error (`502`).

## Acceptance criteria

- [ ] `POST /api/v1/capabilities/rescan` returns `200 OK` with freshly discovered agents/providers and updates `GET /api/v1/capabilities` immediately.
- [ ] `POST /api/v1/providers` probes `<base_url>/models`, persists `providers.yaml`, updates `LiveCatalog` and `SessionEngine`, and returns `{ provider, capabilities }`.
- [ ] `POST /api/v1/providers` returns `400` on invalid URL or inline secret in `api_key_env`, and `502` with a plain-English `detail` when the server is unreachable or returns zero models.
- [ ] `go test -race ./internal/server/... ./cmd/roam/...` passes.

## Test strategy

Add HTTP handler contract tests in `internal/server/` using `httptest.Server` fakes for reachable, failing, and empty `/models` responses, and run `go test -race ./internal/server/... ./cmd/roam/...`.
