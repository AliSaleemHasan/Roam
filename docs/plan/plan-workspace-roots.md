# Workspace roots for a new install — implementation plan

## 1. Executive summary and problem statement

A new user adds a project on the phone and gets "workspace path outside allowed roots: no workspace roots configured". Nothing in startup writes `~/.roam/config.yaml`, and the site never mentions it. This slice adds `roam init`, tells the user on `roam up` and on the site, and stops the phone form from submitting a path that cannot be inside a root.

- Do not overwrite an existing `config.yaml`.
- Do not use the home directory as the default root.
- The server path check stays. The phone check is an earlier explanation.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| `roam init` writes `workspace_roots` | yes | — | One command creates the file the server already requires |
| `roam up` says to run `roam init` when the list is empty | yes | — | Starting the app is when a new user is looking |
| Site Start step and a `config.yaml` example | yes | — | The site is where setup is explained |
| Phone form blocks an empty root list and a path outside a shown root | yes | — | The error they saw happens after submit |
| Picking a root from a file dialog | no | yes | The phone does not see the host filesystem |
| Creating the project directory | no | yes | `git init` still needs an existing directory when that box is checked |

## 3. System architecture

`roam init` writes `~/.roam/config.yaml` on the host. `roam up` loads that file and, when `workspace_roots` is empty, prints the next command while still starting. The site is static text. The phone reads `workspace_roots` from `GET /api/v1/capabilities` and checks the typed path against that list before `POST /api/v1/projects`. The server still rejects a path outside the roots.

```mermaid
flowchart LR
  init[roam init]
  yaml["config.yaml"]
  up[roam up]
  site[site Start]
  phone[phone form]
  api["POST /api/v1/projects"]
  init --> yaml --> up
  site --> init
  phone --> api
  yaml --> api
```

Trust boundary: a workspace root is a directory the daemon may read and write. The default is the directory where the user runs `roam init`, not their home directory. The phone cannot widen that list.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Init | `roam init`, default root is the current directory, `--root` overrides | Write the file inside `roam up`; default to `$HOME` | One explicit command is easy to copy. Home is too wide |
| Existing file | Leave it, and print that it was not changed | Merge a root into the file | A partial merge can break a file the user already edited |
| Startup | `roam up` prints the hint and still starts | Refuse to start | Pairing should not wait on a project root |
| Site | A Start step plus a YAML block, same copy button as the other commands | A new docs site | The Start list is where the other first commands live |
| Phone check | Compare the trimmed path with the shown roots | Only show the server error | The server error is what they already do not understand |

## 5. Data models

No new table. `workspace_roots` stays a YAML list of absolute directories on `Config`.

```mermaid
erDiagram
  CONFIG {
    string workspace_roots
  }
```

No migration. An absent file means an empty list, which is the case this slice fixes by writing the file.

## 6. API and event contracts

`POST /api/v1/projects` is unchanged.

- Body: `name`, `path`, `init_git`.
- A path outside the roots, or an empty root list, is still HTTP 403 with the existing error text.
- `GET /api/v1/capabilities` still returns `workspace_roots`.
- `roam init` writes one document:

```yaml
workspace_roots:
  - "/absolute/directory"
```

- If `config.yaml` exists, the command writes nothing and exits 0.
- If `--root` or the current directory is not an existing directory, the command writes nothing and exits non-zero.

## 7. Errors and resilience

`roam init` names the file it wrote, or says the file already exists and was left unchanged. A missing directory names `roam init --root` and does not create that directory. `roam up` with an empty list prints: run `roam init` in the folder that should hold projects. The phone, when the list is empty, says the same and does not call the API. When the list is present and the path is outside every root, the form says the path must be inside one of the roots shown above and does not call the API. A path the phone accepts can still be rejected by the server after symlink checks. That server detail stays on the form.

## 8. Testing

- `roam init` in a temp directory creates `config.yaml` with that directory as the only root. A second run does not change the file. A missing `--root` does not create a file.
- `roam up` with no roots prints `roam init` and still reaches its existing startup behavior.
- The site Start text includes `roam init` and `workspace_roots`, and a copy button carries `roam init`.
- The phone form with an empty root list does not post and shows `roam init`. A path under a shown root still posts. A path outside those roots does not post.
- Not in this slice: a live phone camera, or editing an existing config by merging roots.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Add `roam init` and the empty-root hint | — | Host command and `roam up` text |
| task-002 | Show init and a config example on the site | task-001 | Start section, no new network call |
| task-003 | Block an invalid project path on the phone | task-001 | Empty list and paths outside the shown roots |

## 10. Security and compliance

The root is a directory the daemon may use for projects. Defaulting to the current directory keeps that choice in the user's hands. The command does not follow a symlink to invent a root it was not given. The phone cannot add a root. The example YAML on the site uses a placeholder path, not a real home directory from this machine. No tokens, emails, or keys are written into the file.

## 11. Rollout and operations

No migration and no flag. After the commits land, rebuild with `make build-pwa` so the phone text is in the binary. The site is the static build. An old binary still has no `roam init`. Rollback is reverting the three tasks. The signal that it worked is a new `config.yaml` from `roam init`, a Start section that shows that command, and a phone form that explains an empty root list instead of submitting it.
