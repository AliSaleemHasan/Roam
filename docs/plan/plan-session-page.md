# Roam — phone session page, stop and delete, and a response mark

## 1. Executive summary and problem statement

The phone session screen stacks the new-session form, the session list, and a short transcript on one page. Stop is the only way to end a session, and it often errors: `POST /api/v1/sessions/{id}/stop` still asks for a checkpoint after the engine has stopped, then `writeAPIError` puts the raw Go error in the problem detail. The Stop button is rendered whenever a session is open, so it stays after the click. There is no delete route and no delete control. The Thinking mark from issue-097 appears as soon as status is `running`, including before the user sends anything. The composer is three stacked controls. Diff is always offered, and a folder that is not a git repo shows the full `git` stderr.

This slice makes stop succeed and hide when it no longer applies, adds a delete that leaves the project folder, shows a response mark only while a turn is in flight, and makes an open session fill the page with the other sessions in a left menu. The composer becomes one row. Diff appears only for a local git working tree.

Non-goals:

- No new palette, downloaded font, theme toggle, or 3D hero. The phone keeps the site tokens.
- No new websocket event and no change to the header status words (`running` stays Thinking in `statusLabel`).
- No chat bubbles and no rewrite of assistant-row joining.
- No GitHub.com check. `vcs_type === "git"` is the gate. A remote is not required.
- No deletion of the project directory, and no edit of `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Stop pauses without a checkpoint and returns a short problem when it cannot | Yes | — | The button stays because the POST fails and the client never stores the new status. |
| Hide Stop unless the session is `running` or `waiting_permission` | Yes | — | A paused session still shows Stop today. |
| Delete the session row and a roam worktree, keep the project folder | Yes | — | The phone has no delete. The user asked for one. |
| Response mark only after a send, with a reduced-motion static word | Yes | — | The current mark treats "no assistant chunk yet" as Thinking. |
| Open session fills the viewport; other sessions open from the left | Yes | — | The stacked list is the layout the user rejected. |
| Composer is one row: prompt, Send, press-to-speak | Yes | — | The stacked form is the ugly box. |
| Diff only when `vcs_type` is `git`, with one short failure sentence | Yes | — | A non-git folder is not a GitHub repo, and the git stderr is the long error. |
| Persistent sidebar on wide screens | No | No | The same left dialog is the menu on every width. A second app nav fights the shell. |
| Swipe-to-dismiss physics and a new icon set | No | If the dialog slide is not enough | Escape, Close, and a backdrop tap already dismiss it. |

## 3. System architecture

The phone PWA talks to the existing daemon over the device session. Session reads and writes stay on `/api/v1`. The websocket still carries `event.input`, `event.chunk`, and `event.status`. This slice adds one route, `DELETE /api/v1/sessions/{id}`, and changes the stop response so a missing checkpoint is success.

```mermaid
flowchart LR
  phone[Phone PWA]
  api[Session HTTP]
  engine[SessionEngine]
  store[SQLite sessions]
  git[Local git]
  phone --> api
  api --> engine
  api --> store
  engine --> store
  api --> git
```

Trust stays where it is. The browser holds the device cookie. The daemon is the only writer of `sessions`, `events`, `checkpoints`, and `permission_prompts`. The project path on disk is not a session record. A roam worktree is a daemon-owned directory and may be removed with the session. The project directory may not.

The session page, when a session is open, is one column: a slim bar (menu, agent and model, status word), the transcript, permission cards, the paused handoff, and one composer row. The app shell (top bar when wide, bottom bar when narrow) stays. The session list and the new-session form leave that column and live in a modal dialog opened from the menu button. With no session open, the Sessions tab still shows the heading Sessions, the start form, and the list, so the first-run screen and the harness path that looks for those labels still have them.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Session menu | Modal `<dialog>` opened with `showModal()` | A persistent sidebar, or `popover="manual"` plus hand-rolled inert | The menu is only a drawer. The browser supplies inert, Escape, and focus return. Do not add `role="dialog"` or a focus trap. |
| Drawer motion | `transform` slide only inside `prefers-reduced-motion: no-preference` | Scroll-driven snap, or a spring library | Reduced motion gets a short opacity cross-fade. No new dependency. |
| Scroll lock | `overscroll-behavior: contain` on `dialog:modal` and `overflow: hidden` plus `overscroll-behavior: contain` on `dialog::backdrop` | `overflow: hidden` on `body` | The body lock removes the scrollbar and shifts the page. |
| Response mark | Native `<progress>` plus the word Responding, opacity pulse opted in | A looping spinner, or the issue-097 quiet rule | The mark tracks the turn. A minutes-long spinner needs a pause control. Stop is the control that ends the turn. |
| Composer | The existing `VoiceInputBar` form, one row | A new chat-bubble composer | The harness finds a form, a textarea, and a submit button named Send. |
| Diff gate | `project.vcs_type === "git"` already on the project JSON | Probe GitHub, or hide Diff only after the git command fails | The type is already stored. A failed command is the long error we are removing. |
| Delete | `DELETE` plus `ON DELETE CASCADE` | A new tombstone column | The user asked to remove the session. Events and checkpoints already cascade. |

## 5. Data models

No new table and no new migration. `sessions.project_id` references `projects(id) ON DELETE CASCADE`, but delete never deletes the project row. `events`, `checkpoints`, and `permission_prompts` reference `sessions(id) ON DELETE CASCADE`, so one `DELETE FROM sessions` removes those rows. `audit_log.session_id` is plain text and stays.

```mermaid
erDiagram
  projects ||--o{ sessions : has
  sessions ||--o{ events : has
  sessions ||--o{ checkpoints : has
  sessions ||--o{ permission_prompts : has
  projects {
    text id
    text path
    text vcs_type
  }
  sessions {
    text id
    text project_id
    text worktree_path
    text status
  }
```

Hot read stays the existing session list by `project_id, updated_at DESC, id DESC`. Delete is one primary-key delete. The client drops that id from its session array. No extra cache.

A roam worktree is removed only through the existing `removeWorktree(projectPath, sessionID)` when that session was created with a worktree. `removeWorktree` targets the session worktree, not `projects.path`.

## 6. API and event contracts

Device cookie, same as the other session routes. No new websocket frame.

`POST /api/v1/sessions/{id}/stop`

- Body: `{}`.
- Success `200`: `session_id` (string), `status` (`paused_resumable` when this call paused it, otherwise the stored status), `checkpoint_id` (string, empty when there is no checkpoint).
- The handler uses the existing `latestCheckpointID` helper, which already maps a missing checkpoint to an empty string. It must not call `LatestCheckpoint` and then fail the request.
- If the engine returns an error after the stored status is `paused_resumable`, the response is still 200 and `checkpoint_id` may be empty.
- If the session row exists but the engine has no in-memory session, and the stored status is `running` or `waiting_permission`, persist `paused_resumable` and return 200. The process is already gone.
- Failure: RFC 9457 problem+json. Detail is `Could not stop this session.` Do not copy `err.Error()` into `detail`. Unknown id stays the existing not-found problem.
- Idempotent: a session that is already `paused_resumable`, `completed`, or `failed` returns 200 with that status and does not start a provider.

`DELETE /api/v1/sessions/{id}`

- No body.
- Success `204` with an empty body, including when the row is already gone.
- Order: if the engine has the session and it is `running` or `waiting_permission`, stop it first. If that stop cannot pause it, return the short stop problem and leave the row. Then remove a roam worktree if this session had one. Then delete the session row. Do not delete or rename `projects.path`.
- Failure: the same short problem as stop, or the existing not-configured problem. No raw git or process text.

`GET /api/v1/projects/{id}/diff`

- Unchanged request. When git cannot read the tree, `detail` is `Could not read the project diff.` The phone still does not open this route unless `vcs_type` is `git`.

Client:

- `parseStopSessionResponse` accepts an empty `checkpoint_id`. `readRequiredString` stays strict for every other field.
- New `deleteSession` sends `DELETE` and treats 204 as success.

## 7. Errors and resilience

Stop and delete do not retry on their own. A second tap is safe: stop on an already paused session returns 200, and delete on a missing row returns 204.

The phone shows one sentence.

- Stop failure: `Could not stop this session.`
- Diff failure: `Could not read the project diff.`
- Delete confirmation is the only blocking dialog besides the session menu. The menu and the confirm dialog are both native modal dialogs. Escape cancels the confirm and does not delete.

`formatApiError` stays as it is. DiffDrawer stops passing the raw detail through, and the stop handler stops putting `err.Error()` in the problem. `roam up` CLI errors stay specific and keep a next step. That rule does not apply to these two phone sentences.

The response mark does not flash more than three times in a second. Its opacity pulse is declared only inside `@media (prefers-reduced-motion: no-preference)`. Reduced motion shows the static word Responding and no animation. The mark is not an `aria-live` region. The header status word is unchanged.

Drawer enter and exit use the same horizontal path. Reduced motion uses opacity only. The dialog sets `overscroll-behavior: contain`, and the backdrop sets `overflow: hidden` and `overscroll-behavior: contain`. Backdrop tap closes by testing the pointer position, not `event.target`. Do not add a second Escape handler on a native modal.

The composer submits from the Send button. If Enter also sends, the handler returns immediately when `event.isComposing` or `event.keyCode === 229`, and it calls `preventDefault` so the textarea does not also insert a newline. Shift+Enter inserts a newline.

## 8. Testing

Pyramid: Go tests for stop and delete, Vitest for the mark, the menu, the composer row, and the Diff and Stop visibility, then the existing verify-roam UI harness with a new run id. Evidence goes under `$ROAM_VERIFY_EVIDENCE` for that run. Do not reuse the layer5 evidence directory.

`TestStopFlushesCheckpointBeforeExit` still expects a checkpoint when the repo has a git HEAD. This slice does not remove that save. It only stops treating a missing checkpoint as an HTTP failure.

Tests this slice is allowed to change, because they lock the behavior the user asked to reverse:

- `web/src/components/SessionStream.thinking.test.tsx` (the mark shows with no events, and it must not animate).
- `web/src/pages/SessionsPanel.controls.test.tsx` and `web/src/pages/SessionsPanel.status.test.tsx`, where the list, the start form, or an always-present Diff button are on the open session page.
- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`, where a session is open and the script still waits for `h1` Sessions or for Project, Agent, and Model outside a dialog.

Record each allow with the repo frozen-test tool before editing. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`. Keep `sessionControls.chrome.test.tsx` green without an edit: Send stays `min-h-11`, `rounded`, `border`, `bg-fg`, `text-canvas`; Press to speak stays quiet; the diff region stays `Project diff`; the diff alert text stays `Could not read the project diff.`

| Behavior | Surface | Check | Connected neighbor |
|---|---|---|---|
| Stop with no checkpoint | HTTP | `control-roam.sh gotest` on `./internal/server/...` and `./internal/session/...`. A paused session returns 200 and an empty `checkpoint_id`. | `endSession` in `useWorkspaceData.ts` stores `response.status`. Vitest asserts the session status becomes `paused_resumable` and the thrown path does not. |
| Stop button | Session page | Vitest: hidden for `paused_resumable`, `completed`, and `failed`; visible for `running` and `waiting_permission`. | `HandoffModal` still shows Stop only in its running branch, and Resume plus Switch Model after pause. The page shows one Stop. The harness wait for Resume and Switch Model still passes. |
| Delete | HTTP and the menu | gotest: project row and `projects.path` remain, session row is gone, second DELETE is 204. Vitest: confirm, then the session leaves the list and the open conversation. | Session list, worktree removal, and the project path. Cancel and Escape leave the row. |
| Response mark | `SessionStream` | Vitest with fake timers. No mark before `event.input`. Mark after a send until assistant or terminal chunks settle. Hidden when status leaves `running`. No `animate` token under reduced motion. | Header `statusLabel` still says Thinking for `running`. Permission cards and the `role="alert"` error stay. The mark stays outside `TerminalView`. |
| Full-page session | Sessions tab | Vitest plus `control-roam.sh ui -- all` after `make build-pwa`. An open session has no stacked list and a menu button that opens a dialog named Sessions. | Harness `verifySessionsScenario` still finds `h1` Sessions, Project, Agent, Model, and Start session when nothing is open. `runLiveMvpScenario` opens the menu when the form is in the dialog. `h2` still contains the agent id. `aria-label="Session stream"` and `aria-label="Terminal"` stay. |
| Composer | `VoiceInputBar` | Existing chrome test plus a row test. Names stay Prompt, Press to speak, and Send. | Harness `fillVoiceComposer` and `clickVoiceSend` find the form, the textarea, and the Send submit. |
| Diff | Session page and `DiffDrawer` | Vitest: no Diff button when `vcs_type` is missing, empty, or `none`; button present when it is `git`. A git failure renders the short sentence and not `command failed: git`. | Projects list still prints `vcs_type`. The harness Diff click on `demo-repo` still sees `No changed files` or `additions`. The non-git `plain-notes` start still raises no alert. |

`make build-pwa` is required before an old `bin/roam` shows the new screen. `control-roam.sh web -- test` is the web suite. Site tests are unchanged and stay green.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Stop pauses without a checkpoint | — | HTTP 200, empty checkpoint id allowed, short problem. |
| task-002 | Delete a session and keep the project | task-001 | 204, cascade the session rows, remove only a roam worktree. |
| task-003 | Show a response mark only while replying | — | Replaces the issue-097 quiet rule. Header words stay. |
| task-004 | Open a session on the whole page | — | Left modal dialog for the list and the start form. |
| task-005 | Make the composer one phone row | task-004 | Same names and ink tokens. One row. |
| task-006 | Hide Diff and Stop until they apply | task-004 | Git gate and the short diff sentence. |
| task-007 | Delete a session from the side menu | task-002, task-004 | One confirm. Leaves the conversation. |

## 10. Security and compliance

Delete and stop use the same device session as the other session routes. Delete is idempotent and never takes a path from the client. The worktree id is the session id the daemon already stored. The project directory is not in the delete set.

The confirm dialog names the consequence: the session is removed and the project folder stays. Escape and Cancel do nothing.

Out of scope: a second auth factor, undelete, and remote wipe of a laptop project.

## 11. Rollout and operations

No migration and no flag. Ship the API before the delete button. The response mark, the full-page session, and the stop response can land in any order. The composer and the Diff and Stop visibility follow the full-page session. The delete button follows both the route and the menu.

Rollback is reverting the commits on `merge/progress-till-now`. Existing `roam.db` files keep working because the schema does not change. A session deleted after the new route cannot be resumed.

After the UI commits, `make build-pwa`, then run the verify-roam web test and `ui -- all` under a new `ROAM_VERIFY_RUN_ID`. Do not merge to `main`.
