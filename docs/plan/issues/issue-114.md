---
id: issue-114
title: Resume a session the process is not holding
parent: null
branch: issue/issue-114
deps: []
source_tasks: [task-001]
domain: api
---

# issue-114: Resume a session the process is not holding

## Intent

`POST /api/v1/sessions/{id}/resume` panics when the row is in `roam.db` and the engine map has no entry. The phone shows "an unexpected internal error occurred". Resume must continue that same roam session.

## Inputs

- `SessionEngine.Resume` locks `ms` before it checks that the map held the id.
- `NewSessionEngine` starts with an empty map. `Get` reads the store.
- `Handoff` already returns before using a missing entry. Resume does not.
- ACP `Resume` calls `session/load` when a native id exists, and only after `loadSession` is true. It does not read `session/resume`. PTY `Resume` always returns unsupported. OpenAI `Resume` starts a completion from the override prompt.
- `agy` is ACP. `grok` is PTY. Both already go through those adapters. Pairing auth is unchanged. Body stays `{ "override_prompt": string }`.

## Outputs

- A stored row of any status, including `completed` and `failed`, is attached as `paused_resumable` in memory and then resumed to `running`.
- The roam id stays. The engine does not branch on agent id. A stored native id calls `provider.Resume`. The ACP adapter calls `session/resume` when that capability is advertised, otherwise `session/load` when `loadSession` is true, and keeps the native id. Replayed load updates are not stored as new events. Neither capability, and PTY resume, returns a typed unsupported error. A load or resume RPC error after initialize returns a typed gone error. Either typed error starts one fresh session whose prompt is the stored checkpoint brief, and the new native id is saved. Spawn or initialize failure is returned and does not start a second process.
- Unknown id: 404 `session: not found`. Unknown agent: 400 `The agent "<id>" is not connected. Connect it, or switch model.` Missing directory, or a worktree path outside the project path: 409 `The session folder is missing. Start a new session.` Spawn failure: 500, the provider text plus ` Check that the agent is installed.`
- Success stays 202. No boot-time attach. No schema change.

## Sub-tasks

1. Attach a stored row that the map does not hold, and resume it without a nil lock or an agent-id branch.
2. Choose `session/resume` or `session/load` from the ACP initialize result, and return typed unsupported and gone errors.
3. On those typed errors, start once with the stored checkpoint brief. Map the missing-agent, missing-folder, and spawn failures to the sentences above.

## Acceptance criteria

- [ ] A new engine resumes a paused ACP row to `running`. Two agent ids both call the one ACP adapter with the stored native id. Evidence: `go test ./internal/session/ -count=1`.
- [ ] The same call on a `completed` row and on a `running` row left by a dead process also returns `running` and does not panic. Evidence: the same test.
- [ ] An advertised `session/resume` is the call that runs, and the native id is unchanged. With only `loadSession`, `session/load` runs and its replay is not stored as new events. A PTY, and an ACP agent with neither capability, starts once and the prompt contains the checkpoint brief. A gone native session starts once and saves the new native id. A spawn failure does not start a second session. Evidence: the same test.
- [ ] Unknown id stays 404 `session: not found`. Unknown agent returns the connect sentence. A missing directory returns the folder sentence. A live in-memory pause still resumes. Evidence: `go test ./internal/session/ ./internal/server/ -count=1`. The existing checkpoint resume test is not edited. List order and websocket replay are unchanged.

## Test strategy

New files only, under `internal/session` and `internal/server`. Fixture: insert a session row, open a second engine on that store, call `Resume`. Proof is the `go test` output. Do not edit existing tests, `cmd/roam/up_lan_test.go`, or `cmd/roam/startup_ux_test.go`. The menu Resume button already posts this route. Its test stays.
