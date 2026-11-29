---
id: issue-057
title: Ask for the workspace folder on any system
parent: null
branch: issue/issue-057
deps: []
source_tasks: [task-001]
domain: api
---

# issue-057: Ask for the workspace folder on any system

## Intent

`roam init` must ask which folder holds projects. The suggestion is a `code` directory inside the home directory, joined with `filepath.Join` and `os.UserHomeDir`, so macOS, Windows, and Linux each get their own path. The current directory is not the default. The user ordered this change on 2026-11-29, so `cmd/roam/init_test.go` may be updated. The reason is that the user must choose the folder, and the old test locks the current directory.

## Inputs

- `cmd/roam/init.go`
- `cmd/roam/init_test.go`
- `cmd/roam/up.go` empty-root hint

## Outputs

- A one-line prompt when stdin is a terminal and `--root` is absent.
- A config file whose root is the accepted suggestion or the typed path.
- A non-zero exit with no file when there is no terminal and no `--root`.

## Sub-tasks

1. Change the init tests. An empty answer writes `filepath.Join(home, "code")` and creates that directory when it is missing. A typed path is used. No terminal and no `--root` writes nothing and mentions `--root`. `--root` still does not prompt and still does not create a missing directory.
2. Implement the prompt. Enter accepts the suggestion. `~` at the start of a typed path means the home directory. A relative typed path is resolved from the current directory. Create the chosen directory only when it is missing and its parent exists. Do not use `MkdirAll`.

## Acceptance criteria

- [ ] The suggestion uses `os.UserHomeDir` and `filepath.Join`, not a hardcoded `/home` or `C:\` string.
- [ ] An empty answer writes that suggestion and creates it when the home directory exists and the folder does not.
- [ ] A typed absolute path is the root. `--root` does not read stdin and does not create a missing directory.
- [ ] No terminal and no `--root` writes nothing, exits non-zero, and names `--root`.
- [ ] An existing `config.yaml` is still left unchanged.
- [ ] `roam up` tells the user to run `roam init` and choose the folder.

## Test strategy

Update `cmd/roam/init_test.go` with the allow reason above. Prompt tests must pass a reader and a terminal flag. They must not open a real terminal. Run `go test ./cmd/roam/ -count=1 -run 'Init|init'`. No live daemon.
