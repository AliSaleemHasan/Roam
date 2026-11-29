# Code elevation — agent models

- Date: 2026-11-29
- Mode: auto-apply
- Scope: production diff `2c7e20aafbd7053db57cb3c17da8e9bd38256985..HEAD` in `internal/config/types.go` (`AgentSpec.Models`) and `internal/server/handlers_projects.go` (`resolvedAgentModels`, `getCapabilities`)

## Summary
Reviewed the optional `models` field on `AgentSpec` and the capabilities list built by `resolvedAgentModels`. Liskov and interface segregation do not apply: there is no subtype and no new interface. Open-closed does not apply: same-id fallback is one lookup, not a switch over agent kinds. Dependency inversion holds: the function takes the loaded specs and does not construct a client. Single responsibility holds: one function owns the resolution rule, and `getCapabilities` only copies that result onto the existing payload. The rule is the agent's own list when it is non-empty, otherwise the first provider with the same id, otherwise empty. `make` plus `copy` returns a non-nil slice, so JSON is `[]` and not `null`, and the handler does not keep the loaded spec's backing array. Provider objects are still filled by the previous loop. No new route, secret, query, or user-supplied URL. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — snapshot clone skips the new models slice
- File: `internal/discovery/merge.go:58`
- Smell: `cloneAgentSpec` copies `Args` and `EnvAllowlist`. `cloneProviderSpec` copies `Models`. `AgentSpec.Models` is not copied, so a snapshot and the cached spec can share that backing array. Nothing in this diff appends to `AgentSpec.Models`. `resolvedAgentModels` already copies before the capabilities response is encoded.
- Change: Not applied. The clone is outside the production diff, and no caller mutates the new slice today.
- Status: deferred

## Tests
No production file was edited, so `go test ./internal/config/ ./internal/server/ -count=1 -run 'TestLoadDirAgentModels|TestLoadDirRejectsUnknownAgentField|TestCapabilitiesAgentModels'` was not re-run. The locked cases stay in `internal/config/agent_models_test.go` and `internal/server/capability_agent_models_test.go`. Those files were not modified.

## Follow-ups
None in the scoped files. Cloning `AgentSpec.Models` in `cloneAgentSpec` can wait until a caller mutates that slice. Blank model strings are operator config, the same as `ProviderSpec.Models`, and this issue does not add a validator.
