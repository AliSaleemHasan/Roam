---
id: issue-104
title: Delete a session from the side menu
parent: null
branch: issue/issue-104
deps: [issue-099, issue-101]
source_tasks: [task-007]
domain: ui
---

# issue-104: Delete a session from the side menu

## Intent

The delete route exists, and the sessions menu exists. Add one delete control in that menu so a person can remove the open session without touching the project folder.

## Inputs

- `DELETE /api/v1/sessions/{id}` from issue-099. `204` is success, including a second call.
- The sessions dialog from issue-101.
- The client has no `deleteSession` helper yet. Add it next to `stopSession` in `web/src/api/client.ts`.

## Outputs

- The open session's row in the dialog has a button named Delete session. It opens a modal `<dialog>` whose title says the session will be removed and the project folder will stay. Actions are Delete session and Cancel.
- Confirm sends DELETE. On 204 the session leaves the list, the conversation closes, and the Sessions home is shown. Cancel and Escape close the confirm and leave the row.
- The confirm is a native modal. Do not add `role="dialog"` or a manual focus trap. Do not delete a project, and do not add a delete control on the Projects page.

## Sub-tasks

1. Add `deleteSession` and a workspace action that drops the session from the client list on 204.
2. Add the confirm dialog on the open session's menu row, with Cancel and Escape as no-ops.
3. Test the confirm, the list update, and that Cancel leaves the session in the document.

## Acceptance criteria

- [ ] Delete session opens a dialog that contains the words project folder. Evidence: a Sessions panel Vitest.
- [ ] Confirm issues `DELETE /api/v1/sessions/{id}` and, on 204, the session row and the conversation are gone. Evidence: the same test.
- [ ] Cancel and Escape do not call DELETE, and the session row remains. Evidence: the same test.
- [ ] A failed DELETE shows one short alert and leaves the session open. Evidence: the same test with a problem response.

## Test strategy

Run `cd web && ./node_modules/.bin/vitest run src/pages/SessionsPanel.controls.test.tsx src/api/workspaceClient.test.ts`. Connected checks are the session list in the dialog and the project list: the project row for that session's project is still rendered after delete. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`. The UI harness is not required to click Delete. `make build-pwa` still runs before a phone binary is claimed to show the control.
