# Code elevation — internal/runner

- Date: 2026-12-11
- Mode: auto-apply
- Scope: `internal/runner/types.go`, `internal/runner/runner.go`, and the ports they call. No production caller imports this package yet (`issue-129` will). Read for the turn contract: `internal/agent` ACP, PTY, and OpenAI adapters; `internal/config` `LoadDir` and `ResolveProviderKey`; `internal/discovery` `Scanner` and `MergeBundle`; `cmd/roam/up.go` `sessionProviders`. Tests were not edited.

## Summary
Reviewed the headless discover and one-turn facade against all 13 dimensions. `Discover` and `Run` load config, scan, and merge. `Run` checks the agent and model, builds an ACP, PTY, or OpenAI provider, streams one turn, applies `PermissionMode`, and `Stop`s on the way out. Missing config directories stay missing. `DiscoverResponse` copies id, protocol, command, args, models, and a base URL with userinfo removed. It does not copy `APIKeyEnv` or `KeychainKey`.

Single responsibility holds: catalog loading, provider construction, and the turn loop are separate functions. Open-closed does not bite: an unknown agent protocol returns `ErrUnknownAgent` instead of being skipped. Liskov does not apply; there is no subtype. Interface segregation holds: `Scanner` is one method, and `Run` does not add dummy methods to `AgentProvider`. Dependency inversion holds at the facade boundary. `Scanner` and `AgentProvider` are injected, and the concrete imports are the packages this facade exists to wrap. Naming is plain. Discovery is one bounded scan per call, not an N+1 query, and it does not hold a database transaction across network IO. Permission handling fails closed: only `PermissionModeAllow` approves, so the zero value denies. There is no shell concatenation, no secret literal, and no new authz or SSRF surface. The process command comes from the operator's own config and is executed by the existing adapters, not by a shell string in this package.

The defect was on the ACP failure path. `session/prompt` runs beside the event stream. When the subprocess dies, the adapter closes `Events` before that RPC error is sitting in the `select`. The closed channel won, and `Run` returned status `completed` with a nil error.

## Counts
- MUST-FIX found / applied: 1 / 1
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Error encapsulation — a closed ACP event stream dropped the prompt error
- File: `internal/runner/runner.go:276`
- Smell: `waitClosed` always returned a completed turn. ACP's read loop closes `Events` from `finish` after it fails the pending `session/prompt`, and that close is ready before `SendInput`'s error is. `select` then took the closed channel and `Run` reported success. Callers could not distinguish a crashed agent from a finished turn. `Stop` still ran, which hid the leak of the process but not the swallowed error.
- Change: `awaitPrompt` waits for the in-flight `SendInput` when that send exists. A non-nil error is returned (a deadline still becomes `ErrTimeout`). A nil send channel is unchanged, so a PTY or OpenAI stream that simply closes still completes. No public API rename.
- Status: applied (`bc0567aedc1f93297924bc83414de18e7985abad`)

### [NICE-TO-HAVE] Testability — OpenAI completion is a 250ms idle timer
- File: `internal/runner/runner.go:251`
- Smell: `*agent.OpenAIAdapter` does not emit `StateCompleted`. `StreamChat` finishes inside `StartSession`, then a goroutine replays chunks. `Run` treats 250ms of silence as the end of the turn. If that replay is late, `Run` returns empty `completed` output and `Stop` drops the queued chunks. The branch is a concrete type assert, so the injected fake provider never hits it.
- Change: Not applied. Have the adapter close the event channel or emit `StateCompleted` when the replay finishes, and wait for that signal instead of the timer.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — provider construction is duplicated on purpose
- File: `internal/runner/runner.go:145`, `cmd/roam/up.go:647`
- Smell: `buildProvider` and `sessionProviders` both construct ACP, PTY, and OpenAI adapters and both ignore `ResolveProviderKey`'s error. They are not the same policy. `sessionProviders` skips an agent whose protocol is neither `acp` nor `pty`. `buildProvider` returns `ErrUnknownAgent` for that protocol. Collapsing them would change one of those outcomes.
- Change: Not applied. Leave both constructors. Do not treat a missing local-provider key as fatal: with a nil keychain the only error is `ErrSecretNotFound`, and Ollama-style providers have no key.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a PTY exit is only a closed channel, and terminal text is not the turn output
- File: `internal/runner/runner.go:276`, `internal/runner/runner.go:451`
- Smell: With no in-flight prompt send, a closed event channel is still success. PTY `finish` records a crash on the session and does not emit it, so `Run` cannot tell a clean exit from a failed one. PTY chunks use stream `terminal`. `assistantStream` keeps `assistant` and `agent` only, so a PTY turn's `Output` stays empty even when the callback saw the text. ACP thoughts stay out of `Output` on purpose.
- Change: Not applied. Emit a terminal error event from the PTY adapter before close. Decide separately whether `terminal` belongs in `Output`; folding it in now would mix prompts and ANSI into the aggregate.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — `Stop` errors are discarded
- File: `internal/runner/runner.go:382`
- Smell: `stopProvider` always calls `Stop` with its own five-second context, then drops the error. A turn that already succeeded stays successful when shutdown times out, and the caller cannot see the cleanup failure. The facade's contract is to invoke `Stop`, not to fail the turn on it.
- Change: Not applied. Join a `Stop` error onto a turn that already failed, or log it, without replacing a completed turn with a cleanup error.
- Status: deferred

## Tests
`go test -race ./internal/runner/... ./internal/agent/... ./internal/discovery/... ./internal/config/... ./cmd/roam/...`

```
ok  github.com/AliSaleemHasan/roam/internal/runner      1.279s
ok  github.com/AliSaleemHasan/roam/internal/agent       (cached)
ok  github.com/AliSaleemHasan/roam/internal/discovery   (cached)
ok  github.com/AliSaleemHasan/roam/internal/config      (cached)
ok  github.com/AliSaleemHasan/roam/cmd/roam             (cached)
```

No test file was edited. The applied fix does not run under the fake provider: that double is not `*agent.ACPAdapter`, so `SendInput` is not in flight when the channel closes. Existing race tests still pass.

## Follow-ups
- Add a regression test for an ACP provider whose event channel closes while `SendInput` returns a non-nil error, once test edits are allowed. The test must not accept status `completed` for that failure.
- Do not merge `buildProvider` with `cmd/roam` `sessionProviders`. Unknown protocols are an error here and are skipped there.
- Do not import `tailscale.com`, `modernc.org/sqlite`, `internal/server`, `internal/store`, `internal/transport`, or `internal/webui` from `internal/runner`.
- No public API renames.
