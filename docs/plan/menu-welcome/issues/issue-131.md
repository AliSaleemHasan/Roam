---
id: issue-131
title: Open Create project and Device from the menu
parent: null
branch: issue/issue-131
deps: [issue-130]
source_tasks: [task-004]
domain: ui
---

# issue-131: Open Create project and Device from the menu

## Intent

Create project and Device close the menu and open the pages that already exist. The menu grows no Settings key. The transcript still paints model text as it arrives.

## Inputs

- `HomePage` section switch for `projects` and `device`.
- `ProjectsPanel` new-project form.
- `web/src/App.shell.test.tsx`, `web/src/pages/HomePageWorkspace.test.tsx`, `web/src/pages/ProjectsPanelPath.test.tsx`, `web/src/components/SessionStream.markdown.test.tsx`, and `web/src/realtime/wsClient.test.ts`.
- `.agents/skills/verify-roam/scripts/control-roam.sh`.

## Outputs

- Create project closes the menu and shows the Projects page, including the heading New project.
- Device closes the menu and shows the Device heading.
- The menu has no control named Settings.
- A rebuilt phone bundle and a UI evidence directory for this issue.

## Sub-tasks

1. Wire the two keys to the existing section switch, then close the menu. Move focus to the destination heading.
2. Lock the shell and projects tests, including the absence of a Settings key.
3. Rebuild with `make build-pwa` and run the phone UI harness. Confirm the stream tests still pass.

## Acceptance criteria

- [ ] Create project shows Projects and the New project form. Device shows the Device heading. The menu has no Settings key. Evidence: `npm test -- src/App.shell.test.tsx src/pages/HomePageWorkspace.test.tsx src/pages/ProjectsPanelPath.test.tsx` in `web/`.
- [ ] Assistant chunks still append in the transcript while a turn is running. Evidence: `npm test -- src/components/SessionStream.markdown.test.tsx src/realtime/wsClient.test.ts` in `web/`.
- [ ] `make build-pwa` succeeds, and `control-roam.sh ui` writes PNGs of the Welcome menu with the three keys at the bottom, the create dialog, the Projects page, and an open conversation. Evidence: the run directory under the verify-roam evidence path.

## Test strategy

Run the Vitest commands from `web/`. Then, from the roam repo root, run `make build-pwa` and `.agents/skills/verify-roam/scripts/control-roam.sh ui` with a new `ROAM_VERIFY_RUN_ID`. Viewports are 390×844 and 1280×800. Proof is the Vitest pass plus the PNG set. Connected neighbor: the stream tests above, because this slice must leave live model text as it is.
