---
id: issue-060
title: Show a download for Windows, macOS, and Linux
parent: null
branch: issue/issue-060
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-060: Show a download for Windows, macOS, and Linux

## Intent

The Start section tells every user to run `curl | sh`. Windows cannot run that. Replace it with the latest release page and the archive each system already gets from Goreleaser. Do not pipe a script into a shell.

## Inputs

- `site/index.html`
- `.goreleaser.yaml` archive formats

## Outputs

- A Start step that links to `https://github.com/roam-dev/roam/releases/latest`.
- Windows named as a zip whose program is `roam.exe`.
- macOS and Linux named as tar.gz archives.
- No `curl`, `| sh`, or `install.sh` in that section.

## Sub-tasks

1. Add a site test that the built Start section rejects `| sh` and `install.sh`, and requires `windows`, `roam.exe`, and both macOS and Linux.
2. Replace the download row. Keep `roam init` and `roam up`.

## Acceptance criteria

- [ ] The built Start section contains the latest release URL.
- [ ] It says Windows uses a zip and the program is `roam.exe`.
- [ ] It says macOS and Linux use a tar.gz.
- [ ] It does not contain `curl`, `| sh`, or `install.sh`.
- [ ] `roam init` and `roam up` remain.

## Test strategy

New test under `site/tests`. Do not edit existing test files. Run `node --test site/tests/*.test.mjs`. No daemon.
