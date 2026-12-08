# A listed session dies when the process no longer holds it

- Date: 2026-12-08
- Type: bug-postmortem
- Questions: Why does Resume show an unexpected internal error? Why does a message to the last session say the session was not found? Which listed sessions are absent from the running process? What has to change so that session still accepts Resume and send? Which failures stay closed?

## Recommendation

Continue the roam session row when the person resumes it or sends to it, including after `roam up` has exited. The row in `roam.db` is the session the phone lists. The in-memory map is only the process that is alive right now. At `095cf1b`, Resume locks that map entry before it checks that the entry exists, so a stored row becomes a nil-pointer panic and HTTP 500. Send looks only at the map and returns `session: not found` even when `GetSession` would succeed.

Do not stop at a clearer sentence. The phone already prints `problem.detail`, and the person asked for the session to keep working. Attach the stored row, then use the existing provider start or load path. A deleted id stays not found. A missing agent or a missing folder stays a failure, and that failure names the next action.

## Verdict table

| Option | Resume of a stored row | Send to that row | Survives process exit |
|---|---|---|---|
| Leave the map as the only live set | Panics. The recoverer writes an internal-error detail [S1][S2] | `session: not found` while the SQLite row remains [S3] | No. `exit_group` ends the process [S5] |
| Return a conflict instead of panicking | No panic, and the session still does not run | Still not found, or a conflict if the check moves | The row is still unused |
| Attach the stored row, then start or load the agent | Same roam id, status running | One delivery of the text or audio | Yes. The database is a disk file [S3]. ACP load or resume is the agent-side reconnect when the agent supports it [S4] |

## Findings

### Resume becomes an internal error

Verified at `095cf1b` in this checkout. `SessionEngine.Resume` loads `ms` from `e.sessions` and then calls `e.Get`. When the row exists, `Get` succeeds. The next statement is `ms.mu.Lock()`. `ms` is nil when the id was not in the map. Go panics when a nil pointer's struct field is evaluated [S1]. `recovererMiddleware` turns that panic into HTTP 500 with detail `an unexpected internal error occurred`. `formatApiError` shows that detail in place of "Could not update the session." The phone Resume control posts `POST /api/v1/sessions/{id}/resume`.

`Handoff` checks `live` before it uses `ms`. Resume does not. A stored session that is not in the map therefore panics on Resume and returns `session: invalid state transition` on Switch Model.

A Resume that runs in the same process after Stop still has the map entry. Stop of a live paused session returns before it deletes the entry. The panic is the path where the row exists and the entry does not.

### Send says the session was not found

Verified at `095cf1b`. `SendInput` returns `ErrSessionNotFound` when the id is absent from `e.sessions`, before it reads the store. `writeAPIError` maps that error to HTTP 404 and puts `session: not found` in `detail` [S2]. The composer is shown for every open session, including one whose status is `paused_resumable`, `completed`, or `failed`. The first Sessions page opens the newest `GET /api/v1/sessions` row. That list is `Store.ListSessions`, ordered by `updated_at` descending. The list does not ask the engine whether it holds the id.

A live paused session would return `session: invalid state transition`, not `session: not found`. The reported send matches the missing-map path. Text input calls `SendInput` directly. Audio input rejects a store status other than `running` or `waiting_permission` before it reaches the engine, so a paused row fails one step earlier with the invalid-transition detail.

### The row outlives the process

`roam up` opens `roam.db` under the config directory with `store.Open`. That path is a file, not `:memory:`. An ordinary SQLite database is a disk file [S3]. `NewSessionEngine` starts with an empty `sessions` map and does not load existing rows. `Close` stops the providers it still holds, marks non-terminal rows `paused_resumable`, and clears the map. The shutdown context is one second, so a slow close can leave a row `running`. `exit_group` terminates every thread in the process and does not return [S5]. The next `roam up` is a new process with an empty map and the same database file.

`stopStoredSession` has the same shape without a restart. Stop of an id that is not in the map writes `paused_resumable` and does not insert a map entry. `runSession` deletes the entry when the state is terminal. The phone can still open that row.

No shipped change in this pin reattaches those rows. `ACPAdapter.Resume` calls `session/load` and refuses the call when the agent did not advertise `loadSession` [S4]. `PTYAdapter.Resume` returns that the adapter does not support resume. `OpenAIAdapter.Resume` starts a completion with the override prompt.

### What has to change

Resume must build a managed session from the stored row when the map has no entry, then start or load the provider. The roam session id stays. A PTY starts a new shell in the stored directory, because that adapter cannot reload a dead terminal. An ACP agent that cannot load the native id starts a fresh agent session in that directory and the new native id is stored. A failure to spawn the agent is returned, not hidden. `completed` and `failed` rows are continuable: the in-memory state is `paused_resumable`, and the existing transition to `running` writes the store.

Send of a row that is not running must use that same continue path and deliver the text or the audio once. A running map entry keeps the current `SendInput`. Switch Model must attach before it applies the handoff brief. A permission whose process is gone is marked expired and does not say the session is missing.

### What stays closed

An id with no row stays `session: not found`. An agent id that is not in the engine catalog stays a provider error, and the detail names the agent and tells the person to connect it or switch model. A work directory that is not on disk stays a failure that tells the person to start a new session. Continue does not create a directory and does not start every stored agent during `roam up`.

## Trade-offs

A PTY continue loses the old terminal scrollback. The new shell is in the same directory. An ACP agent that cannot load starts a new agent conversation under the same roam id, so the phone history remains and the agent's own memory may not. Falling back on every provider error would hide a missing binary, so only the load failure falls back. A one-second shutdown can still leave a row marked `running`; continue treats that the same as a paused row, which avoids a second bug from the timeout.

## Knowledge gaps

- This checkout was read at `095cf1b`. The public blob for that file returned a GitHub 404, so the code citations are the working tree, not a public page.
- The person's daemon log and the stored status at the click were not captured. The two sentences match a row that exists and a map entry that does not. A live paused send would have used the invalid-transition sentence.
- The exact agent error string for a stale native session id depends on the agent. The adapter already returns a distinct "does not support session/load" error before `session/load`, and `session/load` itself returns the RPC error [S4]. Spawn and initialize fail earlier in `ACPAdapter.Resume`.
- A real phone was not driven for this report. The HTTP recoverer and `formatApiError` are the path from the panic and the 404 to the screen.

## Sources

| id | tier | title | url | retrieved |
|---|---|---|---|---|
| S1 | 1 | Go spec: nil pointer field selector panics | https://go.dev/ref/spec#Selectors | 2026-12-08 |
| S2 | 1 | RFC 9457 problem details | https://www.rfc-editor.org/rfc/rfc9457.html | 2026-12-08 |
| S3 | 1 | SQLite databases are normally a disk file | https://sqlite.org/inmemorydb.html | 2026-12-08 |
| S4 | 1 | ACP session load and session resume | https://agentclientprotocol.com/protocol/session-setup | 2026-12-08 |
| S5 | 1 | exit_group terminates the process | https://man7.org/linux/man-pages/man2/exit_group.2.html | 2026-12-08 |
