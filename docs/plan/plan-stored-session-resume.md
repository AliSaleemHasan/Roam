# Roam — keep the last session working

## 1. Executive summary and problem statement

A paired person opens the phone and the newest session is already on screen. Resume answers "an unexpected internal error occurred". A message to that same session answers "session: not found". The row is still in `roam.db`. The running `roam up` process no longer holds it, because the engine map starts empty and nothing puts a stored row back.

This slice attaches that row when the person resumes it, sends to it, or switches its model. The roam session id stays. When the agent protocol can reopen its own session, that is what runs. When it cannot, a new agent process starts and receives the conversation Roam already stored. A permission whose agent process is gone expires instead of claiming the session is missing.

Non-goals:

- No phone layout change. The menu, the composer, and the newest-session open stay as they are.
- No new route, table, or palette. Do not start every stored agent when `roam up` boots.
- No resume code per binary. `agy`, `grok`, Claude, and the rest stay on the ACP, PTY, or HTTP adapter they already use.
- Do not restore a dead PTY scrollback.
- A deleted session id stays not found.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Reopen the agent's own session when its protocol allows it | Yes | — | One ACP adapter already has `Resume`. No per-binary code |
| Start a new agent with Roam's stored conversation when the protocol cannot reopen | Yes | — | PTY and an agent that advertises neither resume nor load |
| Send text or audio to that row, once | Yes | — | The composer is on screen for every open session |
| Switch Model on that row | Yes | — | Handoff uses the same map and currently refuses |
| Expire a permission whose process is gone | Yes | — | Resolve currently says the session is missing |
| Reattach every row at boot | No | If boot latency is acceptable | One session at a time matches the click |
| Restore PTY scrollback | No | — | The PTY adapter cannot resume |
| Edit the phone layout | No | — | The API success is enough for the existing buttons |

## 3. System architecture

The phone talks to the daemon over the existing paired HTTP API. `GET /api/v1/sessions` reads SQLite. `POST /api/v1/sessions/{id}/resume`, `POST /api/v1/sessions/{id}/input`, `POST /api/v1/sessions/{id}/handoff`, and the permission resolve call `SessionEngine`. The engine's `sessions` map holds `*managedSession` values for this process only. `NewSessionEngine` starts that map empty. `roam up` opens `roam.db` from the config directory and constructs the engine after the store is open. On shutdown, `Close` clears the map. The next process has the file and a new map.

Continue is lazy. The first Resume, send, or handoff for an id that is in the store and absent from the map builds one managed session: provider from `agent_id`, project path from the project row, work directory from `worktree_path` or the project path, in-memory state `paused_resumable`. It does not start the provider until the operation that needs it. A second concurrent operation on the same id still hits `beginSessionOp` and returns `session: invalid state transition`.

Trust boundary: the phone is untrusted until the existing pairing cookie passes. The engine and the SQLite file are on the machine that runs `roam up`. The agent subprocess is started with the stored work directory.

```mermaid
flowchart LR
  phone[Phone composer and menu]
  api[Paired HTTP API]
  engine[SessionEngine map]
  db[(roam.db)]
  agent[Agent or PTY process]
  phone --> api
  api --> engine
  api --> db
  engine --> db
  engine --> agent
```

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Session record | Existing SQLite `sessions` row | A second store of live ids | The phone already lists this table |
| Live process | Existing in-memory `managedSession` | Rehydrate every row at boot | Boot would spawn agents nobody asked for |
| Which agent session to reopen | The adapter's advertised capability | A branch on `agy`, `grok`, or any other id | Those binaries already share an adapter |
| ACP continue | `session/resume` when advertised, else `session/load` when `loadSession` is true | A fresh process whenever the process had exited | The agent keeps its own context. Roam already shows the stored transcript |
| No advertised resume or load, including PTY | `StartSession` with the stored checkpoint brief | A `--resume` flag per binary | The protocol cannot hand back a native session |
| Native session gone after a successful initialize | One `StartSession` with that same brief, new native id | Surfacing the load error and stopping | The roam session still has its stored conversation |
| Load replay | Do not append replayed `session/update` events as new roam events | Persisting the replay | The phone transcript would show the old conversation twice |
| Spawn failure | Return the provider error | Fall back again | A missing binary must stay visible |
| Permission | Set `permission_prompts.status` to `expired` | A new table | The status column is unconstrained text |

## 5. Data models

The session row stays the one in `sessions`: `id`, `project_id`, `agent_id`, `model_id`, `worktree_path`, `branch`, `status`, `native_session_id`, `last_event_id`, `updated_at`. The project row supplies `path`. No new column and no migration.

Continue writes the existing status transition to `running` and, when a fresh agent session starts, the new `native_session_id`. A `completed` or `failed` row is treated as `paused_resumable` in memory first, so `canTransition` to `running` applies. The store jumps to `running` on that write.

`permission_prompts.status` gains the value `expired` for a prompt whose process is gone. `pending`, `allow`, and `deny` stay. No index change. The hot read is still one session by primary key, not a list scan.

```mermaid
erDiagram
  PROJECTS ||--o{ SESSIONS : has
  SESSIONS ||--o{ PERMISSION_PROMPTS : has
  PROJECTS {
    text id
    text path
  }
  SESSIONS {
    text id
    text project_id
    text agent_id
    text status
    text worktree_path
    text native_session_id
  }
  PERMISSION_PROMPTS {
    text id
    text session_id
    text status
  }
```

## 6. API and event contracts

Auth on every route stays the existing pairing cookie. No new path. No idempotency key. A second overlapping call for the same session returns 409 `CONFLICT` with detail `session: invalid state transition`.

`POST /api/v1/sessions/{id}/resume`

- Body: existing `{ "override_prompt": string }`.
- The engine does not branch on agent id. A stored `native_session_id` calls `provider.Resume`. The ACP adapter chooses `session/resume` or `session/load` from that process's `initialize` result. `session/resume` wins when both are advertised. Replayed load updates are not stored as new events. Neither capability, and every PTY resume, returns a typed unsupported error. The engine then calls `StartSession` once. The initial prompt is the stored checkpoint brief, bounded by the existing handoff brief limit. A load or resume RPC error after initialize returns a typed gone error, and the engine makes that same one fresh start and saves the new native id. Spawn or initialize failure is returned and does not start a second process.
- Success: 202, existing body, `session.status` `running`. The native id is unchanged when the agent session was reopened.
- Unknown id: 404 `NOT_FOUND`, detail `session: not found`.
- Agent id not in the catalog: 400 `BAD_REQUEST`, detail `The agent "<id>" is not connected. Connect it, or switch model.`
- Work directory missing: 409 `CONFLICT`, detail `The session folder is missing. Start a new session.`
- Agent binary fails to start: 500 `INTERNAL_ERROR`, detail is the provider error plus ` Check that the agent is installed.`

`POST /api/v1/sessions/{id}/input`

- JSON text, or the existing multipart audio file.
- Success: 202 and one accepted user event, as today.
- The text or the audio is submitted once. Reopening a native session sends the new text into that session and does not also paste the checkpoint brief. A fresh start includes the brief and the new text in that one prompt.
- Audio does not check the stored status before the engine. An empty file stays 400.
- Unknown id: 404, same detail as resume.
- A live `running` or `waiting_permission` session keeps today's `SendInput` and does not resume first.

`POST /api/v1/sessions/{id}/handoff`

- Body stays target agent, target model, and note.
- A stored row that is not in the map is attached as paused, then the existing handoff brief runs. The target agent starts new. The previous native id is not loaded into the new agent.
- A live `running` session is still refused with 409 `session: invalid state transition`.
- Unknown id: 404. Unknown target agent: 400 with the connect-or-switch sentence for that target id.

Permission resolve stays its current path and body.

- A live waiting session still delivers the decision to the provider.
- A row that exists while the process is gone: 409 `CONFLICT`, detail `This permission expired. Send a message to continue.` The prompt status becomes `expired`. The provider is not called.

Websocket replay of stored events is unchanged. Live frames start after the session is running again.

## 7. Errors and resilience

The recoverer stays for unexpected panics. Resume must not panic on a nil map entry. Timeouts stay the request context. No retry loop and no circuit breaker. `beginSessionOp` is the overlap guard.

The user sees `problem.detail`. Success shows no alert. A deleted id still shows `session: not found`. The three new sentences name the failure and the next action. A provider error keeps its text and gains the install sentence.

A poison agent event stays the existing failed-session path. Continue may be used again afterwards. Shutdown still has a one-second `Close`. A row left `running` is continuable, so that timeout does not need a new watch.

## 8. Testing

Pyramid: fake-provider tests in `internal/session`, and handler tests in `internal/server` for the four calls. No browser pass. The phone files do not change. Not tested here: a real ACP binary, a real PTY, and a physical phone tap.

New tests only. Do not edit existing test files. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`. If an existing test asserts the old panic or the old 404 for a row that exists, stop. The lead records a frozen-test reason that names the new behavior. Reasons such as "to pass" are banned.

Each check uses a store row and a new `SessionEngine` so the map does not already hold the id.

| Behavior | Surface | Command | Evidence | Connected feature | Connected check |
|---|---|---|---|---|---|
| Resume a stored row | `POST /api/v1/sessions/{id}/resume` | `go test ./internal/session/ ./internal/server/ -count=1` | Two ACP agent ids share one adapter. An advertised resume reopens the stored native id. A PTY, and an ACP agent with neither capability, starts once with the checkpoint brief. No panic | Menu Resume button in `HandoffModal` | Existing button test still posts resume. It is not edited |
| Send text once | `POST /api/v1/sessions/{id}/input` | same `go test` | 202, the text appears once in start, resume, or `SendInput` | `VoiceInputBar` send | Existing composer tests stay. They mock the route |
| Send audio once | multipart `POST /api/v1/sessions/{id}/input` | same `go test` | 202 for a paused stored row, one audio `SendInput`, no empty text prompt | Microphone on the same bar | Existing audio forwarding test for a live session still passes and is not edited |
| Live send | `SendInput` on a running map entry | same `go test` | `Resume` is not called | Stop, then the composer | Existing stop test still pauses a live session and is not edited |
| Switch Model | `POST /api/v1/sessions/{id}/handoff` | same `go test` | 202 for a stored row, handoff brief used, live running still 409 | Switch Model button | Existing handoff test for a live paused session still passes and is not edited |
| Expired permission | permission resolve | same `go test` | 409, detail `This permission expired. Send a message to continue.`, status `expired`, provider not called | `PermissionCard` | A live waiting permission still reaches the provider. That existing test is not edited |
| List and history | `GET /api/v1/sessions` and websocket replay | same `go test` | Order stays `updated_at` DESC. Replay still returns stored events when the map is empty | Newest-session open | No assertion in the session list tests is changed |
| Missing id, agent, and folder | the three posts | same `go test` | 404 `session: not found`; 400 with the connect sentence; 409 with the folder sentence | Session load error on the page | `formatApiError` already shows `detail`. No client change |

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Resume a stored session | — | Attach the row. Reopen through the protocol capability, or start once with the stored brief |
| task-002 | Send to that session | task-001 | Text and audio, once. Live send stays |
| task-003 | Switch model on that session | task-002 | Handoff attaches. A live running session stays refused |
| task-004 | Expire a detached permission | task-003 | Do not say the session is missing |

## 10. Security and compliance

The pairing cookie still gates every route. Continue does not widen who can call the daemon. The work directory must already exist. Continue does not create it and does not accept a path outside the stored project path. If `worktree_path` is set, it must sit inside the project path. Otherwise the project path is the directory.

Secrets stay out of the new sentences. The agent id is the configured id, not a key. The database directory is already created mode `0700`. Tampering with `roam.db` on that machine is out of scope. No new personal data is stored.

## 11. Rollout and operations

No migration, flag, or new process. Replace the `roam up` binary and start it again. Rows written by older builds stay valid. Rollback is the previous binary. A session started by the new binary remains a normal row for the old binary, which will again refuse it after the next restart.

No new metric. Failed continues keep the existing request id on the problem response. The one-second shutdown timeout stays.
