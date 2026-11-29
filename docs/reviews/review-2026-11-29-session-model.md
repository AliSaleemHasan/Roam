# Code elevation — session model catalog

- Date: 2026-11-29
- Mode: auto-apply
- Scope: production diff `5dc3f75fd567f7d39fcaccb263b8f15fa5007ef7..HEAD` in `internal/server/handlers_projects.go` (`configuredModels`) and `internal/server/handlers_sessions.go` (`rejectUnprovidedModel` and its create and handoff call sites)

## Summary
Reviewed the create and handoff guard that rejects a model a configured agent or provider does not list. Liskov and interface segregation do not apply: there is no subtype and no new interface. Open-closed does not apply: membership is an id lookup, not a switch over agent kinds. Dependency inversion holds: the helper reads the specs already mounted on the handler and does not construct a client. Single responsibility holds: `configuredModels` answers whether one id is in the catalog and what models it resolves to; `rejectUnprovidedModel` applies that answer and writes the existing problem+json 400; create and handoff only return when it rejects.

The agent path calls `resolvedAgentModels` and does not copy the same-id precedence rule. A provider-only id uses that provider's own models, which is the third clause of the catalog and the same slice capabilities already returns. Both paths copy before the caller reads them, so the check does not keep the loaded spec's backing array. An id in neither list returns not configured, and the helper does not reject it, so the engine still applies its own provider check. A configured id with an empty resolved list fails closed. The detail is the model and agent ids inside `writeBadRequest`, which JSON-encodes problem+json. No new route, secret, query, or user-supplied URL. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings

None.

## Tests
No production file was edited, so `go test ./internal/server/ -count=1 -run 'TestSessionModelCatalog|TestHandlersMatchPlanContracts'` was not re-run. The locked cases stay in `internal/server/session_model_catalog_test.go` and `internal/server/handlers_test.go`. Those files were not modified.

## Follow-ups
None in the scoped files. Exact id equality is the catalog contract, including the rule that an id which is not in the loaded specs stays on the engine path.
