---
id: issue-081
title: Add missing-folder UX in ProjectsPanel, rebuild embedded PWA, and verify grok models and non-git projects live in browser E2E
parent: null
branch: issue/issue-081
deps: [issue-078, issue-079, issue-080]
source_tasks: [task-004]
domain: ui
---

# issue-081: Add missing-folder UX in ProjectsPanel, rebuild embedded PWA, and verify grok models and non-git projects live in browser E2E

## Intent

With `grok` model discovery (`issue-078`), missing-folder handling (`issue-079`), and optional VCS (`issue-080`) in place on the backend, the web UI must present a clear create-or-cancel choice when a user enters a folder that does not exist, and the real-daemon browser E2E harness must verify all three fixes end-to-end against the real `./bin/roam up --lan` binary.

## Inputs

- `web/src/api/client.ts` (`CreateProjectRequest`, `createProject`)
- `web/src/pages/ProjectsPanel.tsx`
- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`
- `Makefile` (`build-pwa`)

## Outputs

- `CreateProjectRequest` in `web/src/api/client.ts` supports optional `create_dir?: boolean`.
- `ProjectsPanel.tsx` handles `ApiError` with `problem.code === "DIRECTORY_NOT_FOUND"` by showing a clear inline notice that the folder does not exist (without creating the project) along with a **"Create folder & add project"** button (which retries `onAddProject` with `create_dir: true`) and a **"Cancel"** action.
- Embedded PWA rebuilt via `make build-pwa`.
- Real-daemon browser UI E2E (`.agents/skills/verify-roam/scripts/ui-e2e.mjs`) updated to also verify on the real `./bin/roam up --lan` binary:
  1. Selecting `grok (pty)` in **Sessions** populates the **Model** `<select>` with real discovered `grok` models (when `grok` is on `PATH`), alongside `agy (acp)` models.
  2. Entering a non-existent folder in **Projects** shows the missing-folder prompt without creating the project, and clicking **"Create folder & add project"** creates the folder on disk and adds the project (without needing `.git`).
  3. Starting a session on that plain non-git project succeeds without any `.git` / VCS error.
- Desktop and mobile PNG screenshots visually verified.

## Sub-tasks

1. Add `create_dir?: boolean` to `CreateProjectRequest` in `web/src/api/client.ts` and implement the missing-folder prompt ("Create folder & add project" / "Cancel") in `web/src/pages/ProjectsPanel.tsx`.
2. Rebuild `bin/roam` via `make build-pwa` and extend `.agents/skills/verify-roam/scripts/ui-e2e.mjs` to exercise real `grok` model selection, real missing-folder rejection & creation, and real plain non-git project creation + session start against `./bin/roam up --lan`.
3. Run `npm --prefix web test`, `npm --prefix web run build`, `go test -tags embedweb -race -count=1 ./cmd/roam/...`, and `control-roam.sh ui -- all`, visually inspecting the surviving screenshots.

## Acceptance criteria

- [ ] Entering a non-existent folder in **Projects** displays a clear message that the folder does not exist and does not create the project; clicking **"Create folder & add project"** sends `create_dir: true`, creates the folder, and adds the project.
- [ ] In the real browser against `./bin/roam up --lan`, selecting `grok (pty)` populates the Model `<select>` with real `grok` models (`grok-4.7`, etc.).
- [ ] Creating a plain non-git project (no `.git`) and starting a session against it succeeds with zero `"not a git repository"` errors.
- [ ] `npm --prefix web test`, `make build-pwa`, `go test -tags embedweb -race -count=1 ./cmd/roam/...`, and `control-roam.sh ui -- all` all pass with visually verified screenshots.

## Test strategy

Add `web/src/pages/ProjectsPanelMissingDir.test.tsx` covering `DIRECTORY_NOT_FOUND` -> cancel and `DIRECTORY_NOT_FOUND` -> "Create folder & add project" (`create_dir: true`), rebuild with `make build-pwa`, and run `control-roam.sh ui -- all` against the real `./bin/roam up --lan` daemon.
