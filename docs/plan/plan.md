# Choose a workspace root on any system — implementation plan

## 1. Executive summary and problem statement

`roam init` writes the current directory as the workspace root, and the site shows `/home/you/code`. That path does not exist on a Mac or a Windows machine, and it is not a choice. A new user should be asked which folder holds projects. The suggestion is a `code` folder inside their home directory, built with the operating system's own path rules.

- Do not keep the current directory as the default.
- Do not hardcode `/home/you` or a backslash path in the program or on the site.
- `--root` stays a non-interactive override and still refuses to create a missing directory.
- An existing `config.yaml` stays unchanged.
- The user ordered this change, including the tests that lock the current directory and `/home/you/code`.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Terminal prompt with a home-directory suggestion | yes | — | The user chooses the folder on first run |
| Create the chosen folder when its parent exists | yes | — | The suggestion may not exist yet |
| `--root` for scripts | yes | — | A pipe has nobody to ask |
| Site text that does not name a Linux home | yes | — | The example is what a new user copies |
| Phone text that says to choose a folder | yes | — | The old sentence points at the current directory |
| A graphical folder picker | no | yes | The host terminal is where the choice happens |

## 3. System architecture

`roam init` reads one line from the terminal when there is one. It builds the suggestion with `os.UserHomeDir` and `filepath.Join`. The written YAML contains that absolute path. The site and the phone only describe the question. They do not pick a path.

```mermaid
flowchart LR
  term[terminal prompt]
  home[user home directory]
  yaml["config.yaml"]
  site[site Start]
  phone[phone form]
  term --> yaml
  home --> term
  site --> term
  phone --> term
```

Trust boundary: the chosen directory is a workspace root the daemon may use. The suggestion stays inside the home directory. A typed path is whatever directory the user named. `--root` is the same choice without a prompt.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Suggestion | `filepath.Join(home, "code")` | Current directory; `/home/you/code` | Home and separators come from the OS |
| Prompt | One line. Enter accepts the suggestion | A menu of disks; silent default | The user asked to choose, and one line is enough |
| Missing folder | Create it when the parent exists | Refuse until they mkdir | The suggested folder often does not exist yet |
| No terminal | Exit non-zero unless `--root` is set | Fall back to the current directory | A script should not guess a folder |
| Site example | Words, not a Linux path | Keep `/home/you/code` | That path is wrong on macOS and Windows |

`~` at the start of a typed path means the home directory. The rest is joined with `filepath.Join`. A relative typed path is resolved from the current directory because the user typed it. The program does not invent that path.

## 5. Data models

No new stored field. `workspace_roots` remains a list of absolute directories. The suggestion is not stored until the user accepts it.

```mermaid
erDiagram
  CONFIG {
    string workspace_roots
  }
```

No migration. An existing file is still left byte for byte.

## 6. API and event contracts

`POST /api/v1/projects` is unchanged.

- On a terminal, with no `--root`, stdout asks `Workspace root [<suggestion>]: `.
- An empty answer uses the suggestion.
- A typed answer is that path.
- If that directory is missing and its parent exists, init creates the directory and says so.
- If the parent is missing, init writes no file and exits non-zero.
- `--root <existing-dir>` does not prompt and does not create a directory.
- No terminal and no `--root`: no file, non-zero exit, and the output names `--root`.
- The YAML value is the absolute path, quoted, using the OS form that `filepath.Abs` returns.

## 7. Errors and resilience

A missing home directory says that the home directory could not be resolved and does not write a file. A typed path that is a file, not a directory, names that path and writes nothing. Creating a directory uses the parent that already exists, not `MkdirAll` through a missing chain. The second run still leaves an existing file unchanged, including when stdin is a terminal. `roam up` still starts and tells the user to run `roam init` and choose the folder.

## 8. Testing

- A prompt test feeds an empty line and expects `filepath.Join(home, "code")`, with home from the test's home directory. The same test creates that folder when it was missing.
- A second prompt test feeds a typed absolute path and expects that path.
- A non-terminal run without `--root` writes nothing and mentions `--root`.
- `--root` for an existing directory still writes that directory and does not read stdin.
- `--root` for a missing directory still writes nothing and does not create it.
- The site test no longer requires `/home/you/code`. It requires the words that init asks, and that the suggestion is a folder inside the home directory on macOS, Windows, and Linux.
- The phone test requires the words that the user chooses the folder.
- These tests run on this Linux machine. Path joins use `filepath`, so the assertions do not hardcode `/` or `\`.
- Not in this slice: a real Windows or macOS process, or a graphical picker.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Ask for the workspace folder | — | Prompt, suggestion, create when the parent exists |
| task-002 | Remove the Linux path from the site | task-001 | The page describes the question |
| task-003 | Tell the phone the user chooses the folder | task-001 | One sentence on the empty-root form |

## 10. Security and compliance

The suggestion is inside the user's home directory, not the whole home directory. Init creates only the one directory the user accepted, and only when the parent already exists. It does not follow a symlink to invent a different root. `--root` cannot create a directory the user did not already have. No account email or token is written. The site example contains no path from this machine.

## 11. Rollout and operations

No migration and no flag. After the commits land, rebuild with `make build` for the command and `make build-pwa` for the phone sentence. The site is the static page. An old `roam init` still writes the current directory. Rollback is reverting the three tasks. The signal that it worked is a terminal question whose suggested folder is inside the home directory, a site page with no `/home/you/code`, and a phone line that says to choose the folder.
