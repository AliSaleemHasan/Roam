# Roam — quiet session screen

## 1. Executive summary and problem statement

A paired person opens a session to talk to the agent on this machine. The conversation is buried under a tab bar, a Connect / Scan button, an agent and model heading, Diff, Stop, Resume, and Switch Model. The transcript sits in a bordered box, and the composer is another bordered box. The session list already lives in a left dialog, so the page repeats it.

This slice makes an open session the conversation. A small Menu button is the only chrome on that screen. The composer is the main control: a borderless row at the bottom, and the message field takes the width. Voice is a small microphone icon beside that field. Sessions, setup, projects, device, and the rare session actions move into the menu that already exists. The screenshot of a chat app is a layout hint, not a visual to copy.

Non-goals:

- No new route, event, or palette. Site tokens stay. No sparkle, suggestion chips, avatar, gradient, or floating pill.
- No change to pairing, the websocket, stop, resume, handoff, delete, diff, or connect.
- Permission prompts stay in the transcript. Voice stays in the composer.
- No permanent sidebar and no swipe-to-dismiss physics.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Open session is the transcript plus a bottom composer | Yes | — | That is the screen the user rejected. |
| Menu button, named Menu, with no resting border | Yes | — | One control reaches sessions and the other actions. |
| Composer and transcript have no resting border | Yes | — | The boxes are the chrome. Focus still shows a ring. |
| Connect / Scan, Diff, Stop, Resume, and Switch Model live in the menu | Yes | — | They are occasional. The conversation is the job. |
| Projects and Device live in the menu, and the tab bar is removed | Yes | — | Two navigations are the clutter. |
| Quiet home: menu button and one sentence | Yes | — | The list already opens from the menu. |
| URL for the open session | No | Yes | The app has no router. Adding one is a separate slice. |
| Virtualized transcript | No | If a session gets long | The stream already renders. This slice does not change how tokens arrive. |

## 3. System architecture

The phone PWA still talks to the daemon over the paired device session. This slice changes only what `web/` renders. HTTP and the websocket stay as they are.

```mermaid
flowchart LR
  phone[Phone PWA]
  menu[Menu dialog]
  talk[Transcript and composer]
  api[Existing session HTTP]
  phone --> talk
  phone --> menu
  menu --> api
  talk --> api
```

Trust stays where it is. The browser holds the device cookie. The daemon is the authority for sessions, projects, and providers. The menu does not gain a new trust boundary.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Session chrome | Existing React PWA in `web/` | A new screen or a second app shell | The pain is the open session, and the dialog already lists sessions. |
| Menu | The native `<dialog>` in `SessionsMenu` | A custom drawer, or a permanent sidebar on wide windows | The dialog already traps focus, closes on Escape, and closes on a backdrop tap. A sidebar would bring the clutter back beside the transcript. |
| Composer | The existing `VoiceInputBar`, restyled | A new text field, or a floating pill | Voice is the product. A pill is a border in another shape, and it copies the reference shot. |
| Navigation | One menu for sessions, projects, device, and setup | Keep the Sessions / Projects / Device tabs off the session only | A tab bar plus a menu is two ways to move. |
| Review | Vendored Vercel Web Interface Guidelines | An unpinned `npx skills add` installer | The checklist is markdown. The installer is a remote program. The file hash matches the pinned snapshot. |

## 5. Data models

No new entity, column, or cache. A session is still the row the daemon already stores. The menu reads the session list, project list, and capabilities the page already loads.

```mermaid
erDiagram
  SESSION ||--o{ EVENT : streams
  SESSION }o--|| PROJECT : belongs_to
  SESSION {
    string id
    string status
    string agent_id
    string model_id
  }
```

The hot read is still the open session's websocket. This slice does not paginate or cache anything new. No migration.

## 6. API and event contracts

No new operation. The moved buttons call the same routes:

| Action | Request | Auth | Success |
|---|---|---|---|
| Send or speak | `POST /api/v1/sessions/{id}/input` | Device session | Accepted input, as today |
| Stop | `POST /api/v1/sessions/{id}/stop` | Device session | `paused_resumable` |
| Resume | `POST /api/v1/sessions/{id}/resume` | Device session | Session record |
| Switch model | `POST /api/v1/sessions/{id}/handoff` | Device session | Handoff reply |
| Delete | `DELETE /api/v1/sessions/{id}` | Device session | `204` |
| Scan | `POST /api/v1/capabilities/rescan` | Device session | Capabilities |
| Connect | `POST /api/v1/providers` | Device session | Provider and capabilities |
| Diff | Existing project diff read | Device session | Diff, or the short failure sentence |

Errors stay RFC 9457 problem documents. The client still shows one short sentence. Idempotency keys stay on the writes that already send them. The websocket frames are unchanged.

## 7. Errors and resilience

A failed stop, resume, handoff, delete, scan, or connect still shows the existing short sentence. On the open session, that sentence sits above the composer, not in a stack of bordered cards. The menu does not swallow it.

The dialog still closes on Escape and on a backdrop tap. Closing it does not stop the session or discard the composer text. Delete still opens the confirm dialog. Cancel and Escape still leave the session in place.

No new timeout, retry, or circuit breaker. The daemon's current failure behavior is the behavior.

## 8. Testing

The gate for each behavior is a Vitest render of the real component. The command is `npm test` in `web/`, aimed at the files named in the issue. Evidence is the assertion output, not a screenshot of a static page.

After the tests pass, review the touched `web/src` files against `.agents/skills/web-design-guidelines/references/command.md`. The menu button needs an accessible name. The composer needs a label, a focus ring, and no auto-focus. The dialog needs `overscroll-behavior: contain`. The bottom row needs the safe-area inset.

Connected surfaces, and the check for each:

- Pairing has no menu and no tab bar. `App.shell` still renders the pair page without a button named Menu.
- The session list still opens a session and closes the dialog. The existing select test still passes.
- New session still starts from the menu and closes it.
- Delete still confirms, and Cancel still leaves the row.
- Permission cards still render in the transcript while the menu holds Stop.
- Voice send and press-to-speak still post to `/input`. The row test still posts.
- Diff still appears only when `vcs_type` is `git`, and only from the menu.
- Thinking still comes from the stream, not from a header.

What v1 of this slice does not test: a pixel diff of the menu icon, a wide-window screenshot, and a router URL. There is no router.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Hide the tab bar inside an open session | — | Menu gains Projects and Device so those pages stay reachable. |
| task-002 | Pin a borderless composer under the transcript | task-001 | Focus ring stays. The field is not auto-focused. |
| task-003 | Move connect and scan into the menu | task-002 | Same rescan and provider posts. |
| task-004 | Move session actions into the menu | task-003 | Diff, Stop, Resume, Switch Model, and the agent line leave the conversation. |
| task-005 | Make the menu the only navigation | task-004 | The tab bar goes away. The home page stops repeating the session list. |

## 10. Security and compliance

No new data class, secret, or permission. The menu shows the tailscale user and device id only on the Device section, as that page already does. Delete stays behind a confirm. The dialog does not add a second cookie or a new origin.

Out of scope: changing who may pair, what the daemon authorizes, or how the device cookie is set.

## 11. Rollout and operations

No migration, flag, or new environment. The change ships inside the PWA. After the `web/` commits, `make build-pwa` is required before an old binary shows the new screen.

Rollback is reverting the `web/` commits on `merge/progress-till-now` and rebuilding the PWA. Do not merge to `main`.

The work is issues issue-105 through issue-109, in that order, on branch `issue/issue-105`. Do not start them until the list is approved.
