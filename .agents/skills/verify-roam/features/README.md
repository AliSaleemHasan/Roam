# Roam verification map

This directory is the maintained source for verifying the user-facing and developer-facing behavior of `roam`. Read this index before driving the app, then follow the matching feature file as the recipe.

## Baseline preconditions

- Set a unique `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH=/tmp/roam-verify-$ROAM_VERIFY_RUN_ID`, and `ROAM_VERIFY_EVIDENCE=/tmp/roam-verify-evidence-$ROAM_VERIFY_RUN_ID` so concurrent runs never share scratch state.
- Ensure Go is reachable on `PATH` or at `/home/ash/.local/go/bin/go`.
- Run `.agents/skills/verify-roam/scripts/control-roam.sh launch` to build `./bin/roam` with `CGO_ENABLED=0` and verify `roam 0.1.0-dev` readiness.
- Run `.agents/skills/verify-roam/scripts/control-roam.sh doctor` and require `status=OK`.
- Never write scratch or evidence files inside the git repository working tree.

## Driving conventions

- Start every recipe from the baseline state unless its preconditions say otherwise.
- Treat every command as literal. Keep quoted flags, arguments, and paths unchanged.
- Run CLI commands through `.agents/skills/verify-roam/scripts/control-roam.sh cli -- <args...>`. Use `--pty` when proving terminal/PTY behavior.
- Run `Makefile` targets through `.agents/skills/verify-roam/scripts/control-roam.sh make -- <target>`.
- Run targeted Go package test suites through `.agents/skills/verify-roam/scripts/control-roam.sh gotest -- <go test args...>`.
- Run static site checks through `.agents/skills/verify-roam/scripts/control-roam.sh site -- <build|test>`.
- Run `.agents/skills/verify-roam/scripts/control-roam.sh cleanup` after every run (including failed runs). Do not remove `$ROAM_VERIFY_EVIDENCE` during cleanup.

## Proof and skip reporting

- Capture the exact command, stdout, stderr, and exit code for every CLI and `Makefile` check.
- Record the feature ID and sub-feature name in the evidence path (`$ROAM_VERIFY_EVIDENCE/<feature>/<sub-feature>.txt`).
- Stubbed CLI subcommands (`up`, `devices`, `provider`, `agent`, `status`) must be verified against their current stub contract; never claim a stubbed feature is implemented.
- Report an unreachable path with the attempted command and the unmet precondition. Do not report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order:

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-roam.sh` starts with `Preconditions:` and uses labeled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands, and observable proof.

## Features

- [CLI skeleton, help, version, and error handling](./cli-skeleton.md) covers usage output, `version`, stubbed subcommand help/errors, unknown subcommands, and PTY execution.
- [Makefile build, test, race, and vet workflow](./makefile-workflow.md) covers `make build`, `make test`, `make test-race`, and `make vet` with `CGO_ENABLED=0` and Go PATH fallback.
- [Secret-redacting structured logger](./structured-logging.md) covers registered secret redaction, known token prefix redaction, nested groups/errors/structs, and level filtering.
- [Core Go packages: store, config, vcs, forge, discovery, skill, transport, auth, mcp, and agent](./core-packages.md) covers SQLite WAL/migrations/backups/CRUD/auth/events/checkpoints/permissions/audit/pruning, strict YAML config/secrets/workspace-path security, Git driver/worktrees/writer-leases/diff-snapshots, Go-SCM + zero-token CLI forge drivers/resolver, first-run environment auto-discovery/merge + debounced `fsnotify` cache, local skill registry with YAML frontmatter, `tsnet` WireGuard TLS transport / immutable owner bootstrap / dev-only `--lan` listener, Tailscale WhoIs / QR pairing / device cookie / Origin middleware (`internal/auth`), local MCP tool registry / VCS+Forge+Skill+UI tools / JSON-RPC stdio & Unix socket server (`internal/mcp`), and `AgentProvider` / ACP stdio JSON-RPC adapter / CLI+PTY YAML adapter / OpenAI-compat SSE+audio client & 25-turn MCP tool loop (`internal/agent`).
- [Static landing page, Security docs, and Providers/Agents YAML docs (`site/`)](./static-site.md) covers the air-gapped multi-page Vite + Tailwind static bundle (`index.html`, `security/index.html`, `providers/index.html`), Security & YAML docs validation, accessibility/responsive checks, and copy-to-clipboard buttons.
