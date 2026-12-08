---
id: issue-111
title: Open the newest session or the list
parent: issue-110
branch: issue/issue-110
deps: [issue-110]
source_tasks: [task-002]
domain: ui
---

# issue-111: Open the newest session or the list

## Intent

The first Sessions page should be the last session, in its project. With no sessions, the page should be the list and a way to start one. Choosing Sessions later should stay on that list.

## Inputs

- `GET /api/v1/sessions` already returns `items` ordered by `updated_at` descending. Each row has `project_id`. No new API.
- `SessionsPanel` starts with `activeSessionId` null, so a visit shows the sentence "Open the menu to start or continue a session."
- The start form already posts `POST /api/v1/sessions`. The Message field is not focused when a session opens.

## Outputs

- On the first load of `/`, when the list has a row and the person has not chosen a section, the page opens `items[0]` and shows the Message field. The session's project is the one on that row.
- When `items` is empty, the page shows the session list and a button named New session. That button reveals the existing start form. The sentence-only page is gone.
- Choosing Sessions clears the conversation and shows the list. It does not open `items[0]` again until the next visit.
- A failed list shows the existing error and does not open a conversation. `/projects` and `/pair` do not open a session.

## Sub-tasks

1. Open the first listed session once, on the first Sessions paint.
2. Render the empty list and a New session button that shows the start form.
3. Keep the list in place after Sessions is chosen, and point the closed-page tests at that contract.

## Acceptance criteria

- [ ] Two sessions: the page shows the Message field for the newer `updated_at`, and that row's project is the open project. Evidence: `App.closed.test.tsx`.
- [ ] An empty list shows New session and no Message field; the button then shows the Project combobox. Evidence: the same test.
- [ ] After a session is open, Sessions shows the list and hides Message until a row is chosen. Evidence: `App.shell.test.tsx`.
- [ ] `/projects` does not open a session, and `/pair` has no Menu. Evidence: `HomePageWorkspace.test.tsx` and the pair assertion.

## Test strategy

Run `npm test -- src/App.closed.test.tsx src/App.shell.test.tsx src/pages/SessionsPanel.dialog.test.tsx src/pages/HomePageWorkspace.test.tsx` in `web/`. `App.closed.test.tsx` and `SessionsPanel.dialog.test.tsx` currently expect the sentence and a closed catalog. Those assertions change because the first page is the newest session or the list. Update the phone harness so it no longer requires the sentence page before it starts a session. The UI run itself is issue-113. Proof for this issue is the Vitest output.
