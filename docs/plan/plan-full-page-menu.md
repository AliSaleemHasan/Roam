# Roam — full-page menu and a visible composer

## 1. Executive summary and problem statement

A paired person opens the phone app to continue the last coding session. The menu is a narrow left drawer, so the session list and the other destinations do not use the screen. A new visit starts on a sentence instead of that session. The message field is the same color as the page, so it does not read as a place to type. When the software keyboard opens, a bottom field can sit underneath it.

This slice makes the menu a full-page, full-width surface. The first Sessions page opens the newest session and its project. With no sessions, the page is the session list and a New session button. The message field gets a surface and a hairline. The system keyboard stays down until the field is tapped, and the field stays visible once the keyboard is open.

Non-goals:

- No new route, API, event, or palette. Site tokens stay. No sparkle, chips, avatar, gradient, or floating pill.
- No custom on-screen keyboard. The textarea stays. Enter-to-send already ignores a composing key.
- No tab bar. Projects, Device, Connect / Scan, Diff, Stop, Resume, Switch Model, and delete stay where the quiet screen put them.
- The transcript stays unframed. Permission cards stay in the transcript. Delete still asks first.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Menu dialog fills the viewport width and height | Yes | — | The drawer is `min(20rem, 100dvw - 1.5rem)`. |
| Close and Escape dismiss the menu; a tap on its surface does not | Yes | — | A full-page surface has no outside to tap. |
| First Sessions visit opens the newest session and its project | Yes | — | `GET /api/v1/sessions` is already `updated_at` descending. |
| Empty list shows the session list and a New session button | Yes | — | There is nothing to resume. |
| Choosing Sessions shows the list and does not reopen the newest session | Yes | — | The person asked for the list. |
| Message field uses the surface fill and a hairline | Yes | — | The field must separate from the canvas. |
| Composer stays above the software keyboard | Yes | — | The field is the place they type. |
| URL for the open session | No | Yes | The app has no session route. |
| Remember a browser-only "last opened" id | No | If two devices disagree | The daemon order is the source of truth for this owner. |

## 3. System architecture

The phone PWA in `web/` talks to the paired daemon. `SessionsMenu` is a native `<dialog>` opened with `showModal()`. `SessionsPanel` decides whether a conversation is open. `VoiceInputBar` is the composer. `useAppSession` maps `/`, `/projects`, and `/device`. Pairing is a separate page.

The menu stays that dialog. Its box becomes the viewport. The page behind it stays inert, which the browser already does for a modal. The first paint of `/` reads the session list the page already loads and, when the list has a row and the person has not chosen a section, opens the first row. That row's `project_id` is the project. An empty list renders the list and a New session button on the page. The start form stays the form that already posts `POST /api/v1/sessions`.

```mermaid
flowchart LR
  phone[Phone PWA]
  menu[Full-page Sessions dialog]
  list[Session list]
  composer[Composer]
  api["GET /api/v1/sessions"]
  phone --> menu
  phone --> composer
  phone --> list
  list --> api
  api --> phone
```

Trust boundary: the browser holds the pairing cookie. The daemon authorizes the list and the session. This slice does not add a store in the browser.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Menu | The existing native dialog, sized to the viewport | A second page route, or a non-modal side drawer | The dialog already holds the destinations, the list, and the actions. A route is a later slice. |
| Last session | First row of the existing list | `localStorage` of the last opened id | The list is already ordered by `updated_at`. Another browser sees the same row. |
| Field | Existing `bg-surface` and `border-border` | A new color, or a fully rounded pill | The site tokens already have a surface and a hairline. |
| Keyboard | `interactive-widget=resizes-content` plus a visual-viewport inset | A custom keyboard, or focusing the field on open | The system keyboard is the one people can type on. It stays down until they tap. |

## 5. Data models

No new entity and no migration. A session row already has `id`, `project_id`, and `updated_at`. The hot read is the existing list, ordered `updated_at DESC, id DESC`, cursor paginated. The first page's first row is the newest session. This slice does not page further to find an older row. Nothing is cached beyond the list the page already holds.

```mermaid
erDiagram
  PROJECT ||--o{ SESSION : contains
  PROJECT {
    string id
    string name
    number updated_at
  }
  SESSION {
    string id
    string project_id
    number updated_at
  }
```

## 6. API and event contracts

No new operation.

`GET /api/v1/sessions` stays the list. Auth is the existing pairing cookie. The response `items` stay in `updated_at` descending order. The client opens `items[0]` on the first Sessions paint when the person has not chosen a section. A failed list does not invent a session.

`POST /api/v1/sessions` stays the create call behind the existing start form. New session reveals that form. It does not add a second create request.

## 7. Errors and resilience

A failed session list shows the error the page already shows and does not open a conversation. A failed detail for the newest session shows the error the conversation already shows and leaves the person able to open the list. Create, stop, delete, diff, and handoff keep their current sentences. There is no retry loop and no new timeout. The keyboard inset treats a missing `visualViewport` as zero.

## 8. Testing

Pyramid: Vitest for the dialog size contract, the first-page choice, the field tokens, and the keyboard inset. One phone UI run after the last issue, through `.agents/skills/verify-roam` `control-roam.sh ui`, on 390×844 and 1280×800. Headless Chrome does not open a physical software keyboard. The inset test uses fake viewport numbers. A real phone is the human check for the overlay keyboard.

Shipped behaviors:

- Full-page menu. Surface: the Sessions dialog in `web/`. Command: `npm test -- src/pages/SessionsPanel.menu.test.tsx` in `web/`. Evidence: the dialog's stylesheet sizes it to `100dvw` and `100dvh`, Close still dismisses it, and a click on the menu surface does not. Connected: `App.shell.test.tsx` still reaches Projects, Device, and Sessions through that dialog. `SessionsPanel.actions.test.tsx` still finds Diff and Stop inside it. `App.closed.test.tsx` still finds no Menu on the pair page.
- Newest session or the list. Surface: `/` after pairing. Command: `npm test -- src/App.closed.test.tsx src/App.shell.test.tsx src/pages/SessionsPanel.dialog.test.tsx` in `web/`. Evidence: a fixture with two sessions shows the Message field for the newer `updated_at`. An empty list shows a button named New session and no Message field until that button is used. Choosing Sessions after a session is open shows the list and does not show Message until a row is chosen. Connected: `/projects` still renders the projects panel and does not open a session (`HomePageWorkspace.test.tsx`). `/pair` still has no Menu.
- Visible field. Surface: the open-session composer. Command: `npm test -- src/pages/SessionsPanel.composer.test.tsx src/components/VoiceInputBar.row.test.tsx` in `web/`. Evidence: the Message field has the surface fill and a hairline, the transcript has no frame, Press to speak is still the microphone with no visible text, and Send is still ink. The quiet-screen assertion that the field has no border is replaced by this contract.
- Keyboard inset. Surface: the composer and `web/index.html`. Command: `npm test -- src/components/VoiceInputBar.keyboard.test.tsx` in `web/`. Evidence: a shorter visual viewport produces a bottom inset, an equal viewport produces zero, and the field is not focused when a session opens. Connected: the voice row test still sends on Enter and ignores a composing Enter.

The phone proof after the last issue is `control-roam.sh ui -- all`. Evidence is the PNG set: the menu edge to edge, the resumed conversation with the field at the bottom, and the composer still on screen at 390×844. The harness must stop treating a closed sentence page as the first Sessions page.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Make the menu a full page | — | Viewport-sized dialog. Close and Escape only. |
| task-002 | Open the newest session or the list | task-001 | Empty list gets New session. Sessions does not snap back. |
| task-003 | Separate the message field from the page | task-002 | Surface and hairline. Microphone and Send stay. |
| task-004 | Keep the composer above the keyboard | task-003 | System keyboard. Inset when the visual viewport shrinks. |

## 10. Security and compliance

The pairing cookie still authorizes every list and session call. This slice stores no new secret and no last-session id in the browser. The menu is a modal, so the page behind it is inert. Out of scope: a second device racing the same owner, and any change to who may delete a session.

## 11. Rollout and operations

No migration, flag, or new environment. Land on `merge/progress-till-now`. The phone shows the slice after the embedded PWA is rebuilt. Rollback is reverting that branch. The signal that it works is the Vitest files in §8 and the phone UI report. Do not merge to `main`.
