# Code elevation — e2e journey production paths

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `cmd/roam/up.go`, `internal/agent/acp.go`, `internal/agent/openai_provider.go`, `internal/session/engine.go`, `internal/session/permissions.go`

## Summary
Reviewed the production changes since `38c2f16` against all 13 dimensions: permission announce order, ACP JSON-RPC errors on the session stream, and the OpenAI adapter wired from `providers.yaml`. The dominant risk was a failure that still looked healthy. A permission with no stored row could move the session to `waiting_permission`, and the OpenAI adapter dropped stream events once its 64-slot channel filled, before the engine was reading. LSP does not apply: `OpenAIAdapter` does not narrow `AgentProvider`, and `RespondPermission` returns a typed error instead of succeeding as a no-op. The agent-protocol switch was not extended incorrectly. `sessionProviders` is the process composition root, not a handler mixing SQL and policy. No new write path skips authz. The adapter does not log the prompt or the API key, and chat completions go only through the configured client base URL. Permission inserts and the model call are not inside one store transaction, and the extra permission read runs only after a failed insert, not in a loop.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Error encapsulation — a permission was announced without a stored row
- File: `internal/session/engine.go:464`
- Smell: `handleAgentEvent` inserted a prompt only when the id was non-empty, then always published the event and moved to `waiting_permission`. An empty id was announced with no row. A failed insert returned without an error event, so the session stayed `running` while the agent waited for a decision nobody could see.
- Change: Publish the permission and enter `waiting_permission` only after the row exists. A duplicate id for the same session still announces. A missing id, or an insert that did not leave a row, publishes `event.error` and persists `failed` instead.
- Status: applied (`1d5b6da`)

### [MUST-FIX] Error encapsulation — OpenAI stream events were discarded
- File: `internal/agent/openai_provider.go:93`
- Smell: `complete` ran the whole chat completion before returning the handle, and `emit` dropped on a full channel. The engine does not read that channel until `StartSession` or `Resume` returns, so any stream past 64 chunks lost the only copy of those events. `Stop` closed the channel without canceling the HTTP call.
- Change: Keep every completion event and replay it to the consumer after the call returns. Block on the session channel instead of dropping. `Stop` cancels the chat request and waits for in-flight sends before closing the channel. Stream failures still return to `Resume`/`StartSession`, so a failed handoff can roll back. The request body is not logged.
- Status: applied (`e0bf1a2`)

### [NICE-TO-HAVE] Error encapsulation — a provider key failure is ignored
- File: `cmd/roam/up.go:439`
- Smell: `sessionProviders` discards `ResolveProviderKey`. With a nil keychain the only error is a missing secret, and a local provider is allowed to have no key. A future keychain error would register the same empty-key adapter.
- Change: Not applied. Do not fail `roam up` on `ErrSecretNotFound`. Surface any other vault error without logging the key.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — an ACP error emit can stall the RPC reply
- File: `internal/agent/acp.go:475`
- Smell: `handleResponse` emits `event.error` before it delivers the buffered RPC reply. `emit` waits on the event channel or `stopCh`. During `StartSession` nobody is reading yet, so 64 earlier frames leave the read loop stuck until the caller cancels and `stop` runs. The journey prompt path already has a consumer, and the e2e agent does not fill the buffer before `TOKEN_LIMIT`.
- Change: Not applied. Delivering the reply first would let `stop` win the select and drop the error event that the checkpoint depends on.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — an OpenAI turn is only the latest user message
- File: `internal/agent/openai_provider.go:136`
- Smell: `StartSession`, `Resume`, and `SendInput` each send one user message. The handoff brief is that message on purpose. A later `SendInput` does not include it. `OpenAILoop` already keeps history, but it also runs tools this adapter does not.
- Change: Not applied. One caller does not justify folding the adapter into the tool loop.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a provider id that matches an agent id is skipped
- File: `cmd/roam/up.go:436`
- Smell: `sessionProviders` keeps the ACP or PTY adapter when a provider id collides, and does not say so. Handoff to that id never reaches the configured base URL. Config validation does not compare the two id spaces.
- Change: Not applied. Rejecting the collision belongs in config validation, which is outside this diff.
- Status: deferred

## Tests
`export PATH="/home/ash/.local/go/bin:$PATH"`

`go test -count=1 ./internal/session/` — passed (`ok github.com/AliSaleemHasan/roam/internal/session 0.360s`).

`go test -count=1 -race ./test/e2e/ -timeout 180s` — passed (`ok github.com/AliSaleemHasan/roam/test/e2e 10.061s`).

No test files were edited.

## Follow-ups
- If an ACP agent can emit more than 64 frames before the matching RPC reply during `StartSession`, deliver that reply without dropping the error event.
- Multi-turn OpenAI history, if a later issue needs it, should be an explicit transcript on the adapter rather than the MCP tool loop.
- No public API renames.
