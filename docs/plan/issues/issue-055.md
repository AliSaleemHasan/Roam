---
id: issue-055
title: Show roam init and a config example on the site
parent: null
branch: issue/issue-055
deps: [issue-054]
source_tasks: [task-002]
domain: ui
---

# issue-055: Show roam init and a config example on the site

## Intent

The site Start section never mentions workspace roots. Add `roam init` and a `config.yaml` example so a new user can see the file and the rule that a project path must sit inside one of those roots. Keep the page static. No fetch.

## Inputs

- `site/index.html`
- `site/src/styles/landing.css`
- issue-054's command name `roam init`

## Outputs

- A Start step for `roam init` with a copy button.
- A YAML example whose key is `workspace_roots` and whose path is a placeholder, not a real home directory.
- One sentence that a project path must be inside a listed root.

## Sub-tasks

1. Add a site test that the built page contains `roam init`, `workspace_roots`, and a copy button for `roam init`.
2. Add the step and the example with the existing Start markup.

## Acceptance criteria

- [ ] The Start section shows `roam init` and a copy button whose value is `roam init`.
- [ ] A `config.yaml` example includes `workspace_roots` and says a project path must be inside one of those directories.
- [ ] `roam up` and the QR step remain on the page.
- [ ] The site source does not call `fetch`.

## Test strategy

New test under `site/tests`. Do not edit `site/tests/site.test.mjs`. Run the site test runner. No browser daemon.
