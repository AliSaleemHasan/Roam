# Code elevation — cmd/roam-runner

- Date: 2026-12-11
- Mode: auto-apply
- Scope: `cmd/roam-runner/main.go`, `cmd/roam-runner/cli.go`, and the `internal/runner` calls they make (`Discover`, `Run`, `PermissionMode`, `ErrTimeout`, `ErrUnknownAgent`, `ErrUnknownModel`). Tests were not edited. `internal/runner` itself was elevated earlier today (`docs/reviews/review-2026-12-11-runner.md`).

## Summary
Reviewed the standalone CLI against all 13 dimensions. `main` installs `SIGINT`/`SIGTERM` on one context and exits with `run`'s code. `run` dispatches `discover`, `run`, `help`, and `version`. Discover and run write JSON to stdout and diagnostics to stderr. Exit codes stay `0`, `1`, `2`, and `124`. `--stream` writes NDJSON events and a final `event.result`. Permission mode defaults to deny. Version and help stay in this main package: `cmd/roam` disagrees on `--version`/`-version`, and a shared command file would pull `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui` into this binary.

Single responsibility holds at the process edge: `main` owns signals, `run` owns dispatch, and `runOutcome` owns the exit-code policy. Open-closed does not bite: two commands do not need a plugin switch. Liskov does not apply. Interface segregation does not apply; this package defines no interface. Dependency inversion holds: the binary is the composition root and calls the runner facade, which already accepts a `Scanner` and an `AgentProvider`. Naming is plain. There is one catalog scan per command, not an N+1 query, and no database transaction is held across IO. Discover responses still drop userinfo in the runner. No shell string is built from the agent id, workdir, or prompt. The prompt file is the operator's own path.

The defect was signal handling during prompt load. `signal.NotifyContext` consumes `SIGINT` and `SIGTERM` until `stop` runs, and `stop` runs only after `run` returns. `loadPrompt` blocked in `io.ReadAll` / `os.ReadFile` and did not watch that context, so a runner waiting on stdin or a stuck `--prompt-file` ignored both signals.

## Counts
- MUST-FIX found / applied: 1 / 1
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Error encapsulation — prompt reads ignored the signal context
- File: `cmd/roam-runner/main.go:11`, `cmd/roam-runner/cli.go:307`
- Smell: `NotifyContext` keeps the default terminate behavior disabled until `run` returns. Stdin and `--prompt-file` were blocking reads on the same goroutine and never selected on `ctx.Done`. A caller stopped on a prompt (a terminal, an open pipe, or a fifo passed as `--prompt-file`) could not be interrupted with `SIGINT` or `SIGTERM`. Orchestrators had to `SIGKILL`. The cancellation error was swallowed, so it also could not be reported as a failed run.
- Change: `readAllContext` waits on the read and on `ctx.Done`. `readFileContext` closes the file on the way out so a canceled file read unblocks. A context error is returned unwrapped and `writeContextResult` sends it through `runOutcome`, which already maps cancel to exit `1` with a failed JSON document and a deadline to exit `124`. Usage errors such as a missing file stay exit `2`. No public API rename.
- Status: applied (`474ba038f2734a066ae90b3803d5ec4873d71039`)

### [NICE-TO-HAVE] Error encapsulation — config-dir failure drops the stdout write error
- File: `cmd/roam-runner/cli.go:222`
- Smell: When `resolveConfigDir` fails, the JSON document is written with `_ = writeJSON`. Every other result path prints a write error on stderr. The config error and exit `1` are still visible, so the primary failure is not hidden.
- Change: Not applied. Check the write error the same way `writeDiscoverFailure` does, without changing the exit code.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — discover `--timeout` cannot outlast the runner's 6s scan
- File: `cmd/roam-runner/cli.go:135`, `internal/runner/runner.go:104`
- Smell: The CLI puts `--timeout` on the `Discover` context. `loadCatalog` then adds its own 6s deadline whenever `Scanner` is nil, which is every CLI call. A shorter flag wins because the parent deadline cancels the child. A longer flag, including `--timeout 0`, still dies at 6s. ACP probes are separately capped at 5s, so raising only the outer deadline would not let one probe run longer.
- Change: Not applied. If the caller already set a deadline, keep it; apply `defaultDiscoveryTimeout` only when the context has none. Leave the 5s ACP probe cap alone unless a plan raises both together.
- Status: deferred

### [NICE-TO-HAVE] Naming — the echoed agent id is not the id that was looked up
- File: `cmd/roam-runner/cli.go:182`, `cmd/roam-runner/cli.go:228`
- Smell: The empty check uses `strings.TrimSpace`, and `lookupTarget` trims before comparing, but `RunRequest.AgentID` keeps the raw flag. `--agent " foo "` can resolve and then print `" foo "` in the JSON `agent` field.
- Change: Not applied. Pass the trimmed id into `RunRequest` so the document matches the catalog id.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a second signal waits out Stop
- File: `cmd/roam-runner/main.go:11`, `internal/runner/runner.go:380`
- Smell: After the first signal cancels the run, `NotifyContext` stays registered until `run` returns. `stopProvider` uses a fresh 5s context and ignores the signal context. A second `SIGINT` or `SIGTERM` during that stop does not restore the default kill behavior. The first signal still cancels the turn; this only covers the cleanup window.
- Change: Not applied. Restoring the default disposition on the first signal would let the second signal kill the process before `Stop` returns, which fights the cleanup contract. Leave the bounded stop in place.
- Status: deferred

## Tests
`go test -race ./cmd/roam-runner/... ./internal/runner/... ./cmd/roam/...`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam-runner   5.980s
ok  github.com/AliSaleemHasan/roam/internal/runner   1.279s
ok  github.com/AliSaleemHasan/roam/cmd/roam          25.650s
```

No test file was edited. Existing prompt, JSON, stream, and exit-code cases still pass. They do not send `SIGTERM` while the prompt read is blocked, so the new cancel path is not what those tests exercise.

## Follow-ups
- Add a regression test that `SIGTERM` during a blocked stdin read exits `1` with a failed JSON document on stdout, and does not hang or exit `2`. Test edits were out of scope here.
- Do not merge version or help handling into `cmd/roam`. The commands disagree, and a shared file would pull forbidden imports into this binary.
- Do not import `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/transport`, or `internal/webui` from `cmd/roam-runner`.
- No public API renames.
