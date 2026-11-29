# Install and home paths on every system — implementation plan

## 1. Executive summary and problem statement

The site tells a new user to install with `curl | sh`. That command needs a Unix shell, so it does not run on Windows. The release already builds `roam.exe` inside a Windows zip, and macOS and Linux tar.gz archives. The site and the CLI help also say `~/.roam`. A tilde path is not how Windows names a home directory. The program already stores config in `.roam` inside the home directory from `os.UserHomeDir`. This slice makes the instructions match that.

- Do not add a second install script that pipes into PowerShell.
- Do not change how the config directory is resolved.
- Do not make PTY agents work on Windows in this slice.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Start section names Windows, macOS, and Linux archives | yes | — | The curl pipe is the reported failure |
| No script piped into a shell | yes | — | The same pattern is unsafe and OS-specific |
| Site and CLI say "home directory" instead of `~/` | yes | — | The tilde is the other user-facing Unix path |
| An `install.ps1` | no | no | Another pipe-into-shell, and the zip already exists |
| Windows PTY | no | yes | A terminal agent is a separate runtime, not an install step |
| A Makefile that runs on Windows | no | yes | That is a developer tool, not the public install |

## 3. System architecture

Goreleaser already publishes one archive per system. The site is static text that points at the latest release page and names the archive. The CLI help string describes the same home directory `DefaultDir` already uses. No new download server.

```mermaid
flowchart LR
  release[GitHub release archives]
  site[site Start]
  help[roam init help]
  home[home directory .roam]
  release --> site
  help --> home
```

Trust boundary: the user downloads the archive from the project release. The site does not fetch it. Config stays on the machine.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Install | Release page plus the archive name for each system | One `curl \| sh`; a PowerShell pipe | The archives already exist. A pipe needs a shell the other system does not have |
| Windows file | zip, program name `roam.exe` | Assume `sh` exists | Goreleaser packs Windows as a zip |
| Unix file | tar.gz for darwin and linux | One Linux-only URL | macOS and Linux are both tar.gz and both are not Windows |
| Config path in prose | "the .roam directory in your home directory" | Keep `~/.roam` | The code already uses `UserHomeDir` and `filepath.Join` |
| Help flag | Same sentence, not a tilde | Print the resolved path | Help text is static. The resolved path differs per machine |

## 5. Data models

No new stored field. `DefaultDir` stays `filepath.Join(home, ".roam")`.

```mermaid
erDiagram
  CONFIG_DIR {
    string home
    string name
  }
```

No migration. Existing directories are not moved.

## 6. API and event contracts

No HTTP change.

- The Start section links to `https://github.com/roam-dev/roam/releases/latest`.
- It names a Windows zip and `roam.exe`, and a tar.gz for macOS and Linux.
- It does not contain `curl`, `| sh`, or `install.sh`.
- `roam init --help` does not contain `~/`.
- Providers and security pages do not use `~/` as the way to name the config directory.

## 7. Errors and resilience

A wrong archive is a download mistake, not a daemon error. The page says to pick the archive whose name contains the system: `windows`, `darwin`, or `linux`. If the release page is down, the page has no fallback host. The CLI still starts when the help text changes. No new exit code.

## 8. Testing

- A site test fails if the built Start section contains `| sh` or `install.sh`, and it requires `windows`, `roam.exe`, `darwin` or macOS, and `linux`.
- A site test fails if the providers or security page uses `~/` for the config directory, and it requires the words "home directory".
- A CLI test fails if `roam init --help` contains `~/`.
- Not in this slice: running the binary on a Windows machine, or a graphical installer.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Replace the curl install with per-system archives | — | Site Start only |
| task-002 | Name the config directory without a tilde | — | Providers, security, and init help |

## 10. Security and compliance

The site does not tell anyone to pipe a downloaded script into a shell. The user downloads an archive from the existing release and runs the binary. No new host is introduced. No token or home path from this machine is written into the page.

## 11. Rollout and operations

No migration and no flag. The site is the static build. The help text is in the next `make build`. An old page still shows `curl | sh`. Rollback is reverting the two tasks. The signal that it worked is a Start section a Windows user can follow, and help text that does not mention `~/`.
