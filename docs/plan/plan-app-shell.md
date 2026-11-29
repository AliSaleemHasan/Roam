# App shell matches the site — implementation plan

## 1. Executive summary and problem statement

The phone app in `web/` still looks like a slate-and-sky dashboard. The public site is black and white, system type, a wordmark, and a text nav whose current page is underlined. A person who opens the site and then pairs the phone should see the same product. This slice restyles the existing app. It does not change pairing, sessions, or the API.

- Colors come from `site/src/theme/tokens.css`. No second palette, no sky accent, no mint.
- The marketing 3D phone stays on the site. The app does not embed it.
- The phone is the main window. Narrow and wide layouts share one nav.
- Behavior tests stay. Presentation tests may change because this plan changes the look.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Site tokens on the app, light and dark | yes | — | The slate and sky values are the mismatch |
| Wordmark and text nav, phone and desktop | yes | — | The site header is the template |
| Session, project, device, pair, and voice surfaces in that system | yes | — | Those are the screens a paired phone shows |
| Native dialogs for handoff, diff, and permission | yes | — | Those overlays are still custom cards |
| A theme toggle | no | no | The site follows the system scheme |
| The 3D hero inside the app | no | no | It is a marketing scene, not a control |
| New session features | no | yes | This slice does not change what the app does |

## 3. System architecture

The site and the app are two Vite builds. The site stays static and does not fetch. The app still talks to the local Roam API and the session socket. They share one set of color tokens. The app maps those tokens into its Tailwind theme so screens stop naming slate and sky.

```mermaid
flowchart LR
  tokens[site tokens]
  site[static site]
  app[phone app]
  api[local Roam API]
  tokens --> site
  tokens --> app
  app --> api
```

Trust boundary: the app is still only reachable on the tailnet or the LAN. This slice does not add a network call, a font download, or an analytics request.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Color | Site tokens, `color-scheme: light dark`, `light-dark()` with a `prefers-color-scheme` fallback | A toggle; keep slate and recolor buttons | The site already does this. A toggle is a second source of truth |
| Type | The site system stack | A downloaded display face | The site rejected a special face. A download also breaks the air gap on the site and adds a request in the app |
| Nav | One list. Top bar when it fits, bottom bar on a narrow window, `aria-current="page"` plus an underline | Keep the slate sidebar; a drawer | The site nav is a text row. Three items fit a bottom bar on a phone. Color alone must not mark the current page |
| Surfaces | Hairline rules, the site button and code block | Keep rounded cards and soft shadows | That card kit is the look the site was rewritten to leave |
| Overlays | `<dialog>` opened with `showModal()` | A positioned div | The dialog element owns focus, Escape, and the top layer |
| Motion | Only in answer to an action, and only inside `prefers-reduced-motion: no-preference` | Entrance fades on every panel | Scattered fades read as decoration |

The app keeps Tailwind for layout utilities. Token names in the theme point at the site variables. Component CSS for the wordmark, nav, buttons, and code blocks follows the site class patterns rather than inventing a third system.

## 5. Data models

No new stored entity. The session, project, and device records stay where they are. The only new structure is the color tokens the app already reads under different names.

```mermaid
erDiagram
  COLOR_TOKEN {
    string name
    string light
    string dark
  }
```

No migration. No client cache of theme state. The scheme is the system preference.

## 6. API and event contracts

No HTTP or WebSocket change.

- `POST /api/v1/pair` is unchanged.
- Session, project, and voice calls are unchanged.
- The nav does not change the URL. Section state stays in the existing client store.
- A dialog does not add a route.

## 7. Errors and resilience

The words on errors stay. The pair screen still says when the code is missing, and a failed session load still says what failed. Empty lists stay an invitation to start a session or add a root, in the same short voice. A dialog that fails to open leaves the underlying action available. There is no new retry. Loading keeps the word "Checking session" beside any spinner, and the spinner does not run when the user prefers reduced motion.

## 8. Testing

- A web test fails if the app theme still names the slate or sky hex values, and it checks that the app foreground and background resolve from the site ink and ground tokens.
- A render test checks the wordmark, one nav, `aria-current="page"`, and that the current item is not indicated by color alone.
- Existing pair, session, and permission tests keep their behavior assertions. Class-name assertions that require `rounded-2xl` or a sky accent are updated because this plan removes that look.
- Handoff, diff, and permission overlays render a `dialog`.
- After the screens land, open the app at a narrow width and a wide width and use the pair screen, the nav, a session, and one dialog. Keyboard focus must not sit under the bottom bar.
- Not in this slice: a screenshot pixel match, a live tailnet, or a change to the site hero.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Point the app theme at the site tokens | — | Drop slate and sky. `color-scheme` on the root. `theme-color` follows ground |
| task-002 | Restyle the shell and the pair screen | task-001 | Wordmark, one nav, safe area, site buttons |
| task-003 | Restyle session, project, and device surfaces | task-001 | Same type, rules, and code blocks. No behavior change |
| task-004 | Use native dialogs for overlays | task-001 | Handoff, diff, and permission. Focus and Escape |

## 10. Security and compliance

No new data, no new secret, no new origin. Tokens stay in CSS. The device cookie and the pairing token are untouched. Forced-colors mode keeps borders as borders, not as shadows. Contrast stays at least 4.5:1 for text and 3:1 for controls, using the site ink, quiet, and rule values that already meet that on white and on black. Out of scope: public hosting, a theme toggle that could disagree with the system, and any third-party font or script.

## 11. Rollout and operations

No migration and no flag. After the commits land, rebuild with `make build-pwa` and start `roam up` again. An older embedded bundle still shows the slate shell. Rollback is reverting the four tasks. The signal that it worked is a phone screen whose background, type, wordmark, and current-page underline match the site, in both light and dark, with the session controls still doing the same work.
