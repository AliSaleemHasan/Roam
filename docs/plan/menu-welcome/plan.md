# Roam — welcome menu

## 1. Executive summary and problem statement

A paired person opens Menu to get back to a coding session. The dialog currently stacks section buttons, the new-session form, Connect / Scan, the project switcher, Diff, Stop, and Switch Model in one scrolling column. The forms belong on their own surface. The menu should open as a quiet list.

This slice keeps the full-page dialog. It starts with Welcome, lists the sessions the phone already loaded, and pins three text keys at the bottom: Create or update session, Create project, and Device. Create and update open a separate dialog. Create project opens the Projects page. Diff and Stop move onto the open conversation. Live model text is already on the transcript, so this slice does not add a stream.

Non-goals:

- No Settings key. The app has no settings page.
- No new route, API, event, palette, icon, pill, or gradient.
- No second streaming pipeline. Token output already reaches the phone.
- The empty Sessions page may keep its existing New session button. That button is outside the menu.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Welcome heading, session rows, pinned bottom keys | Yes | — | The menu is a list plus three actions. |
| Create or update session opens its own dialog | Yes | — | The form leaves the menu. |
| Create project opens the Projects page | Yes | — | The new-project form is already on that page. |
| Device stays a bottom key | Yes | — | It is the paired-phone page, and the menu is how you open it. |
| Diff and Stop on the open conversation | Yes | — | They leave the menu and stay reachable. |
| Settings key | No | If a settings page exists | There is no settings page today. |
| A new live-token channel | No | — | SSE deltas, ACP chunks, the websocket, and SessionStream already paint the reply as it arrives. |

## 3. System architecture

The phone PWA in `web/` talks to the paired daemon. `SessionsMenu` is the native dialog. `SessionsPanel` decides what that dialog contains and when a conversation is open. `HomePage` still switches Sessions, Projects, and Device. `NewSessionForm`, `HandoffModal`, `ConnectProviderCard`, and `ProjectsPanel` stay the writers. This slice only moves where they are mounted.

```mermaid
flowchart LR
  menu[Welcome menu]
  rows[Session rows]
  createKey[Create or update session]
  projectKey[Create project]
  deviceKey[Device]
  form[Session dialog]
  projects[Projects page]
  device[Device page]
  talk[Open conversation]
  menu --> rows
  menu --> createKey
  menu --> projectKey
  menu --> deviceKey
  rows --> talk
  createKey --> form
  projectKey --> projects
  deviceKey --> device
```

Trust boundary: the browser holds the pairing cookie. The daemon authorizes every list and write. This slice stores nothing new in the browser.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Menu | The existing full-page dialog | A new route for the menu | The dialog already opens from Menu and already traps focus. |
| Create and update | One second dialog | A dedicated route | The forms already exist. A route would add a URL the app does not have. |
| Create project | The existing Projects section | A second copy of the project form in a dialog | The page already has the form, the path check, and the missing-directory prompt. |
| Device | The existing Device section, labeled Device | A Settings label | Nothing on that page is app settings. |
| Live tokens | The current websocket chunks | A new SSE route from the phone | The daemon already forwards each delta. |

## 5. Data models

No new entity and no migration. A session row already has `id`, `project_id`, `agent_id`, `model_id`, `status`, and `updated_at`. The menu reads the list the page already holds. Order stays `updated_at` descending, then `id` descending. The menu does not filter by project and does not page further than the list already loaded.

```mermaid
erDiagram
  PROJECT ||--o{ SESSION : contains
  PROJECT {
    string id
    string name
  }
  SESSION {
    string id
    string project_id
    string status
    number updated_at
  }
```

## 6. API and event contracts

No new operation.

`GET /api/v1/sessions` stays the list. Auth is the pairing cookie. The menu renders `items` in the order received. A failed list shows the error the page already shows.

`POST /api/v1/sessions` stays behind `NewSessionForm` in the create dialog. Success still opens the created session.

The paused-session handoff stays behind Switch Model. Connect and rescan stay behind Connect / Scan. Add project stays behind the Projects page form. Stop and diff stay the calls they are today, invoked from the conversation.

## 7. Errors and resilience

A failed session list shows the existing alert inside the menu and still shows the three keys. A failed create, handoff, connect, or add-project shows the sentence that form already shows, inside its own dialog or page. Stop and delete keep their current alerts on the conversation. There is no new timeout, retry loop, or idempotency key. Closing the create dialog does not reopen the menu.

## 8. Testing

Pyramid: Vitest for the dialog contract and the moved controls. One phone UI run after the last issue, through `.agents/skills/verify-roam` `control-roam.sh ui`, on 390×844 and 1280×800.

Shipped behaviors:

- Diff and Stop on the conversation. Surface: an open session in `web/`. Command: `npm test -- src/pages/SessionsPanel.controls.test.tsx src/pages/SessionsPanel.actions.test.tsx` in `web/`. Evidence: Diff and Stop are outside the sessions dialog, Diff still opens the diff, and Stop still ends a stoppable session. Connected: delete still asks first (`SessionsPanel.delete.test.tsx`). The composer still sends (`SessionsPanel.composer.test.tsx`). Permission cards still render in the transcript (`SessionsPanel` permission coverage in the actions test).
- Welcome menu. Surface: the sessions dialog. Command: `npm test -- src/pages/SessionsMenu.fullpage.test.tsx src/pages/SessionsPanel.menu.test.tsx src/App.closed.test.tsx src/App.shell.test.tsx` in `web/`. Evidence: the dialog heading is Welcome, the loaded sessions are rows, the dialog has no project switcher and no text field, and the bottom keys are Create or update session, Create project, and Device. Close and Escape still dismiss it. A row opens that session and closes the dialog. Connected: the pair page still has no Menu (`App.closed.test.tsx`). The empty Sessions page still offers New session outside the dialog (`App.resume.test.tsx`).
- Create or update dialog. Surface: the key in the menu. Command: `npm test -- src/pages/SessionsPanel.dialog.test.tsx src/pages/SessionsPanel.connect.test.tsx src/pages/NewSessionForm.test.tsx` in `web/`. Evidence: the key closes the menu and opens a dialog that contains the new-session fields. A paused session with a checkpoint also shows Switch Model in that dialog. Connect / Scan is in that dialog and absent from the menu. A successful create opens the new session. Connected: handoff still updates a paused session through the existing Switch Model dialog.
- Projects and Device keys. Surface: the menu, then `/` section state. Command: `npm test -- src/App.shell.test.tsx src/pages/HomePageWorkspace.test.tsx src/pages/ProjectsPanelPath.test.tsx` in `web/`. Evidence: Create project shows the Projects heading and the New project form. Device shows the Device heading. The menu has no Settings key. Connected: the transcript still appends assistant chunks while a turn is running (`npm test -- src/components/SessionStream.markdown.test.tsx src/realtime/wsClient.test.ts` in `web/`).

The phone proof after the last issue is `control-roam.sh ui` with a new run id. Evidence is the PNG set: the Welcome menu edge to edge with the three keys at the bottom, the create dialog, the Projects page, and an open conversation with Diff or Stop on the page. The stream screenshots are the neighbor check that replies still paint in the transcript.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Move Diff and Stop onto the open session | — | Same rules. Gone from the menu. |
| task-002 | Shape the menu as Welcome and open sessions | task-001 | Rows, three pinned keys, no fields. |
| task-003 | Open create or update session in a modal | task-002 | Form, Switch Model, Connect / Scan. |
| task-004 | Open Create project and Device from the menu | task-003 | No Settings key. |

## 10. Security and compliance

The pairing cookie still authorizes every list and write. This slice adds no secret, no new stored id, and no new origin. Session titles and project names stay text nodes. Out of scope: who may delete a session, and any change to the pairing cookie.

## 11. Rollout and operations

No migration, feature flag, or new environment variable. The phone bundle is rebuilt with `make build-pwa` before the UI proof. Rollback is reverting the issue branch. Do not merge to `main`. Land on `merge/progress-till-now`.
