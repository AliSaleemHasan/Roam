---
id: issue-061
title: Name the config directory without a tilde
parent: null
branch: issue/issue-061
deps: []
source_tasks: [task-002]
domain: ui
---

# issue-061: Name the config directory without a tilde

## Intent

The site and `roam init --help` say `~/.roam`. That tilde is not a Windows path. The directory is already `.roam` inside the home directory from `os.UserHomeDir`. Say that. Do not change `DefaultDir`.

## Inputs

- `site/providers/index.html`
- `site/security/index.html`
- `cmd/roam/init.go` help text

## Outputs

- Providers and security pages say the files live in the `.roam` directory in the home directory.
- `roam init --help` does not contain `~/`.
- YAML examples on the providers page still parse. Do not put a fake secret in them.

## Sub-tasks

1. Add a site test that providers and security pages do not contain `~/` and do contain "home directory". Add a CLI test that `roam init --help` does not contain `~/`.
2. Replace the user-facing tilde paths. Leave the code that joins the home directory and `.roam` as it is.

## Acceptance criteria

- [ ] Providers and security HTML do not contain `~/`.
- [ ] They say the config files are in the `.roam` directory in the home directory.
- [ ] `roam init --help` does not contain `~/` and still describes the config directory.
- [ ] Existing provider YAML example tests still pass.

## Test strategy

New tests under `site/tests` and `cmd/roam`. Do not edit existing tests. Run the site suite and `go test ./cmd/roam/ -count=1 -run 'Init|Help|help'`. No daemon.
