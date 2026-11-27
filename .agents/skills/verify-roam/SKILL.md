---
name: verify-roam
description: >
  Launch, inspect, and drive the real roam Go CLI binary, Makefile build/test/vet
  workflow, internal Go packages (agent, auth, config, discovery, forge, logging, mcp, server, session, skill, store, transport, vcs), testdata/fake-agent, mobile PWA (web/), and static
  landing site (site/), capturing surviving proof artifacts outside tracked git files.
---

# Verify Roam

Scripted verification guide for `roam` written for a cold agent mid-task. Always drive the real compiled binary (`./bin/roam`), real `Makefile` targets, real Go package suites (`internal/{agent,auth,config,discovery,forge,logging,mcp,skill,store,transport,vcs}`), and real `site/` build/test commands — never infer behavior from source code alone.

## Surface and Isolation

- **Primary surface**: Short-lived Go CLI (`./bin/roam`, built from `./cmd/roam` with `CGO_ENABLED=0`).
- **Secondary surfaces**: `Makefile` developer workflow (`build`, `test`, `test-race`, `vet`), internal Go packages (`internal/agent`, `internal/auth`, `internal/config`, `internal/discovery`, `internal/forge`, `internal/logging`, `internal/mcp`, `internal/server`, `internal/session`, `internal/skill`, `internal/store`, `internal/transport`, `internal/vcs`), deterministic `testdata/fake-agent` binary, mobile PWA (`web/`, React + TypeScript + Vite + Tailwind + Vitest), and the air-gapped static landing & quickstart site (`site/`, Vite + Tailwind CSS + TypeScript).
- **Future surfaces (currently stubbed)**: `up`, `devices`, `provider`, `agent`, `status` print `roam <cmd>: not implemented yet` with exit code `1`.
- **Isolation**: Multiple verification runs can execute concurrently as long as each sets a distinct `ROAM_VERIFY_RUN_ID`. Every invocation isolates `HOME`, `XDG_CONFIG_HOME`, and `TMPDIR` inside `ROAM_VERIFY_SCRATCH=/tmp/roam-verify-$ROAM_VERIFY_RUN_ID` and writes proof files to `ROAM_VERIFY_EVIDENCE=/tmp/roam-verify-evidence-$ROAM_VERIFY_RUN_ID`. Never share `ROAM_VERIFY_SCRATCH` across concurrent runs.

## Launch

For this short-lived CLI, launching means building `./bin/roam` once with `CGO_ENABLED=0`, preparing an empty scratch directory, and proving the binary is usable (not merely present).

Go is installed at `/home/ash/.local/go/bin/go` on this host and may not be on the default `PATH`. Both the helper script and manual commands fall back to `PATH="/home/ash/.local/go/bin:$PATH"` when `go` is absent.

```bash
export ROAM_VERIFY_RUN_ID="run-$(date +%Y%m%d-%H%M%S)-$$"
export ROAM_VERIFY_SCRATCH="/tmp/roam-verify-$ROAM_VERIFY_RUN_ID"
export ROAM_VERIFY_EVIDENCE="/tmp/roam-verify-evidence-$ROAM_VERIFY_RUN_ID"

.agents/skills/verify-roam/scripts/control-roam.sh launch
```

What `launch` does:
1. Resolves `go` (`PATH` first, then `/home/ash/.local/go/bin`).
2. Creates empty `$ROAM_VERIFY_SCRATCH/{home,config,tmp}` and `$ROAM_VERIFY_EVIDENCE`.
3. Runs `make build` (`CGO_ENABLED=0 go build -o bin/roam ./cmd/roam`).
4. Runs `./bin/roam version` in the isolated scratch environment and requires exit code `0` and output matching `roam 0.1.0-dev`.

## Doctor

One read-only check verifying the toolchain, built binary, freshness against `cmd/roam/*.go`, git revision, and live `version` output:

```bash
.agents/skills/verify-roam/scripts/control-roam.sh doctor
```

Doctor exits `0` only when:
- `go` resolves and prints its version.
- `./bin/roam` exists, is executable, and is not older than any file in `cmd/roam/`.
- `./bin/roam version` exits `0` and prints `roam 0.1.0-dev` on stdout with empty stderr.

## Drive

Read `.agents/skills/verify-roam/features/README.md` and the relevant feature file before driving. All commands run through the bundled helper so environment isolation and evidence capture stay consistent:

- **Drive CLI (separate stdout/stderr capture)**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh cli \
    --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/version.txt" \
    -- version
  ```
- **Drive CLI in an isolated PTY** (uses `script -q -e -c` from `util-linux`):
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh cli --pty \
    --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/help-pty.txt" \
    -- --help
  ```
- **Drive a `Makefile` target**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh make \
    --evidence "$ROAM_VERIFY_EVIDENCE/makefile-workflow/test.txt" \
    -- test
  ```
- **Drive targeted Go package tests (uncached + race detector)**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh gotest \
    --evidence "$ROAM_VERIFY_EVIDENCE/structured-logging/go-test-race.txt" \
    -- -v -count=1 -race ./internal/logging
  ```
- **Drive the static landing site (`site/`)**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh site \
    --evidence "$ROAM_VERIFY_EVIDENCE/static-site/build.txt" \
    -- build
  .agents/skills/verify-roam/scripts/control-roam.sh site \
    --evidence "$ROAM_VERIFY_EVIDENCE/static-site/test.txt" \
    -- test
  ```
- **Drive the mobile PWA (`web/`)**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh web \
    --evidence "$ROAM_VERIFY_EVIDENCE/web-pwa/build.txt" \
    -- build
  .agents/skills/verify-roam/scripts/control-roam.sh web \
    --evidence "$ROAM_VERIFY_EVIDENCE/web-pwa/test.txt" \
    -- test
  ```
- **Drive real browser UI E2E scenarios & capture PNG screenshots (`site/` and `web/`)**:
  ```bash
  .agents/skills/verify-roam/scripts/control-roam.sh ui \
    --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" \
    -- all
  ```
  Runs headless Chrome via CDP (`scripts/ui-e2e.mjs`) against the built `site/dist/` and `web/dist/` bundles across mobile (`390x844`) and desktop (`1280x800`) viewports, asserts zero console/page errors, air-gap compliance on `site/`, interactive copy/pairing/retry/navigation flows, and writes PNG screenshots plus `ui-report.json` into `$ROAM_VERIFY_EVIDENCE/ui/`.

## Evidence

- **Location**: `$ROAM_VERIFY_EVIDENCE/<feature-slug>/<check-name>.txt` (default `/tmp/roam-verify-evidence-$ROAM_VERIFY_RUN_ID/...`). Keep evidence outside the git working tree so `git status` stays clean and evidence survives scratch cleanup.
- **Proof standards**:
  - Exercise the real compiled `./bin/roam` binary, real `Makefile` targets, real Go package suites (`internal/{agent,auth,config,discovery,forge,logging,mcp,skill,store,transport,vcs}`), and real `site/` build/test commands — never bypass the CLI or mock internal functions.
  - Every CLI proof artifact must record the exact command, stdout, stderr, exit code, and timestamp.
  - Every build/test proof artifact must record the target invoked, full output, exit code, and observable side effects (e.g., `bin/roam` size and `CGO_ENABLED=0` static build, `site/dist/{index.html,security/index.html,providers/index.html}` output).
  - Stubbed commands (`up`, `devices`, `provider`, `agent`, `status`) must be verified for their documented current behavior (`--help` exits `0`, bare invocation exits `1` with `not implemented yet`) — never report them as implemented.

## Cleanup

Run cleanup after every verification pass, including failed runs:

```bash
.agents/skills/verify-roam/scripts/control-roam.sh cleanup
```

What `cleanup` does:
1. Kills only PIDs recorded in `$ROAM_VERIFY_SCRATCH/pids` (never kills by process name).
2. Deletes `$ROAM_VERIFY_SCRATCH` recursively.
3. Preserves `$ROAM_VERIFY_EVIDENCE` untouched and prints the surviving artifact paths so you can confirm evidence survived cleanup.

## Helpers

- [control-roam.sh](./scripts/control-roam.sh): Executable bash harness supporting `launch`, `doctor`, `cli`, `make`, `gotest`, `site`, `web`, `ui`, and `cleanup`.
- [ui-e2e.mjs](./scripts/ui-e2e.mjs): Zero-dependency Node + Chrome DevTools Protocol (CDP) driver that serves `site/dist/` and `web/dist/`, executes real interactive UI scenarios on desktop and mobile viewports, and captures surviving PNG screenshots + `ui-report.json`.

## Feature Map

See [features/README.md](./features/README.md) for baseline preconditions, driving conventions, and individual feature recipes:
- [CLI skeleton, help, version, and error handling](./features/cli-skeleton.md)
- [Makefile build, test, race, and vet workflow](./features/makefile-workflow.md)
- [Secret-redacting structured logger](./features/structured-logging.md)
- [Core Go packages: store, config, vcs, forge, discovery, skill, transport, auth, mcp, and agent](./features/core-packages.md)
- [Static landing page, Security docs, and Providers/Agents YAML docs (`site/`)](./features/static-site.md)
