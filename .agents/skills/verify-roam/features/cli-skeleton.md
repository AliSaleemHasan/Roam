# CLI skeleton, help, version, and error handling

The `roam` CLI prints usage and available subcommands, reports its version string, exposes per-command help for stubbed commands, and returns clear stderr messages and exit codes for stubbed or unknown subcommands.

## Sub-features

- `cli-usage` prints the top-level usage banner and all six subcommands when invoked with no arguments or a help flag.
- `cli-version` prints `roam 0.1.0-dev` on stdout with exit code `0`.
- `cli-stub-help` prints `Usage: roam <cmd> [flags]` with exit code `0` for each stubbed subcommand (`up`, `devices`, `provider`, `agent`, `status`).
- `cli-stub-error` prints `roam <cmd>: not implemented yet` on stderr with exit code `1` when a stubbed subcommand is invoked without a help flag.
- `cli-unknown` prints `roam: unknown subcommand "<name>"` and a usage hint on stderr with exit code `2`.
- `cli-pty` renders usage cleanly when attached to an interactive PTY.

## How to get to it (user POV)

- Run `./bin/roam`, `./bin/roam --help`, `./bin/roam -h`, or `./bin/roam help` in a terminal.
- Run `./bin/roam version` in a terminal.
- Run `./bin/roam <up|devices|provider|agent|status> --help` or `./bin/roam <up|devices|provider|agent|status>` in a terminal.
- Run `./bin/roam <unknown>` in a terminal.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- `.agents/skills/verify-roam/scripts/control-roam.sh launch` succeeded.
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reported `status=OK`.

- **Top-level help.** Request CLI usage. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/help.txt" -- --help`. Exit code is `0`, stderr is empty, and stdout begins with `Usage: roam <command> [flags]` listing `up`, `devices`, `provider`, `agent`, `status`, and `version`.
- **No-argument invocation.** Run bare `roam`. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/no-args.txt" --`. Exit code is `0` and stdout matches `--help`.
- **Version output.** Request the version string. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/version.txt" -- version`. Exit code is `0`, stderr is empty, and stdout is `roam 0.1.0-dev`.
- **Stubbed subcommand help.** Request help for `up`. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/up-help.txt" -- up --help`. Exit code is `0`, stderr is empty, and stdout is `Usage: roam up [flags]`.
- **Stubbed subcommand error.** Invoke `status` directly. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/status-stub.txt" -- status` (expect non-zero exit). Exit code is `1`, stdout is empty, and stderr is `roam status: not implemented yet`.
- **Unknown subcommand.** Invoke a nonexistent command. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/unknown.txt" -- nonexistent-subcommand` (expect non-zero exit). Exit code is `2`, stdout is empty, and stderr contains `roam: unknown subcommand "nonexistent-subcommand"` and `Run 'roam --help' for usage.`.
- **Interactive PTY check.** Run help inside a PTY. Run `.agents/skills/verify-roam/scripts/control-roam.sh cli --pty --evidence "$ROAM_VERIFY_EVIDENCE/cli-skeleton/help-pty.txt" -- --help`. Exit code is `0` and the PTY transcript contains `Usage: roam <command> [flags]` and all six subcommands.

## Gotchas

- `control-roam.sh cli` forwards the real exit code of `bin/roam`. In scripts with `set -e`, guard expected non-zero checks (`status` -> `1`, unknown subcommand -> `2`) so the harness does not abort before asserting the exit code.
- Stubbed subcommands only check `args[0]` for `-h`, `--help`, or `help`; passing flags before `--help` hits the `not implemented yet` path.
- Under `--pty`, `script` merges stderr into the PTY stream and emits `\r\n` line endings; use non-PTY mode when proving stdout/stderr separation.
- `./bin/roam` is gitignored (`bin/`). Re-run `launch` after any edit under `cmd/roam/` or `doctor` will fail on binary freshness.
