---
id: issue-058
title: Describe the workspace question without a Linux path
parent: null
branch: issue/issue-058
deps: [issue-057]
source_tasks: [task-002]
domain: ui
---

# issue-058: Describe the workspace question without a Linux path

## Intent

The site Start section shows `/home/you/code`. That path is wrong on macOS and Windows. Replace it with a description of the question `roam init` asks. The suggestion is a folder inside the home directory. The user ordered this change on 2026-11-29, so `site/tests/start-init.test.mjs` may drop the `/home/you/code` requirement. The reason is that the example must not be a Linux home path.

## Inputs

- `site/index.html`
- `site/tests/start-init.test.mjs`
- issue-057's prompt

## Outputs

- Start text that says `roam init` asks for the folder.
- The words macOS, Windows, and Linux, and that the suggestion is inside the home directory.
- No `/home/you` string on the page.

## Sub-tasks

1. Update the site test so it rejects `/home/you` and requires the question, the three system names, and `roam init`.
2. Replace the YAML example path with words. Keep the copy button for `roam init` and keep `roam up`.

## Acceptance criteria

- [ ] The built Start section does not contain `/home/you`.
- [ ] It says `roam init` asks for the folder that should hold projects.
- [ ] It says the suggestion is inside the home directory on macOS, Windows, and Linux.
- [ ] The copy button for `roam init` and the `roam up` step remain.
- [ ] The page does not call `fetch(`.

## Test strategy

The user ordered the edit to `site/tests/start-init.test.mjs`. Run `node --test site/tests/*.test.mjs`. No daemon.
