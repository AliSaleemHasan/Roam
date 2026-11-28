# Code elevation — roam CLI

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `cmd/roam/up.go`, `cmd/roam/qr.go`, `cmd/roam/devices.go`, `cmd/roam/manage.go`, `cmd/roam/cli.go`, `internal/session/engine.go`

## Summary
Reviewed the `roam up` boot path, QR printing, device and project commands, provider and agent add, and the optional `DefaultUseWorktree` flag against all 13 dimensions. Liskov and interface segregation do not apply: `staticWhoIs` implements `WhoIs` in full, and no interface forces a dummy method. Dependency inversion is not a blocker: `cmd/roam` tests call `run` with a temp `--config-dir`. Config files and `roam.db` stay under that directory; an empty `--config-dir` is the only path to `~/.roam`. The dominant risk was fail-open success: an unspecified listen address was printed as loopback, and a provider or agent probe could persist YAML when the configured URL had not itself succeeded or when the document violated config rules. `DefaultUseWorktree` stays optional. A nil pointer still means worktree-on, and a request pointer still wins. Checkpoint, resume, handoff, and permission behavior were not changed.

## Counts
- MUST-FIX found / applied: 3 / 3
- NICE-TO-HAVE found / applied: 5 / 0

## Findings

### [MUST-FIX] Security — an unspecified listen address became a loopback pairing URL
- File: `cmd/roam/up.go:364`
- Smell: `absoluteBase` rewrote an empty host, `0.0.0.0`, or `::` to `127.0.0.1`. `tsnet` listens on `:443`, so the QR was `https://127.0.0.1:443/pair?code=...` and the pairing secret targeted the scanner's loopback, not the daemon. `AllowedOriginHost` was that same `:443` string, which does not match a tailnet `Origin` and does match `Origin: http://:443`.
- Change: Print a base and mint a pairing token only when the socket host is a specific address. Otherwise log the error and keep serving without a token. Pin `Origin` to that socket address, or leave it empty so the existing middleware compares `Origin` to the request `Host`. `--lan` still prints `http://127.0.0.1:<port>/pair?code=...`.
- Status: applied (`25f1aac`)

### [MUST-FIX] Security — the connectivity check followed redirects
- File: `cmd/roam/manage.go:274`
- Smell: `provider add` and `agent add` wrote YAML after `http.Client` followed redirects. A `302` from the configured URL to some other host that returned `200` was treated as success, so the saved URL was not the URL that answered. Userinfo in the URL was also probed and then stored in YAML.
- Change: Reject any probe URL that is not `http` or `https` or that contains userinfo. Do not follow redirects (`ErrUseLastResponse`). A non-2xx response, including a redirect, returns before any YAML write.
- Status: applied (`832b3fe`)

### [MUST-FIX] DRY — add wrote config the loader rejects
- File: `cmd/roam/manage.go:308`
- Smell: `api_key_env`, `keychain_key`, `prompt_regex`, and `env_allowlist` are validated only inside `config.LoadDir`. `provider add` and `agent add` wrote the file first. `sk-live-...` in `--api-key-env` was stored even though the next load refuses inline secrets.
- Change: Marshal the merged document, `LoadDir` those bytes from a temporary directory under `--config-dir`, and replace `providers.yaml` or `agents.yaml` only when that load succeeds. The same bytes are what get renamed into place. A refused connectivity check still returns before this step.
- Status: applied (`1923ec2`)

### [NICE-TO-HAVE] Error encapsulation — shutdown discards flush and prune errors
- File: `cmd/roam/up.go:163`
- Smell: `eng.Close`, `Server.Shutdown`, transport close, and both `PruneExpired` calls drop their errors. A failed checkpoint flush on the way out still looks like a clean cancel. The hourly prune uses `context.Background()`, so it is not tied to shutdown.
- Change: Not applied. Surfacing `Close` would change the cancel exit code, and the retention ticker is best-effort.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a failed QR still counts as ready
- File: `cmd/roam/up.go:358`
- Smell: `renderPairingQR` logs and returns nil after the pair URL is already on stdout. The URL remains usable; the ASCII code is missing.
- Change: Not applied. Failing the daemon after the URL is printed is worse than a stderr note.
- Status: deferred

### [NICE-TO-HAVE] Performance & data access — device list is one unbounded query
- File: `cmd/roam/devices.go:56`
- Smell: `ListDevices` returns every row. `countProjects` already pages. Paired devices are a handful of rows, not a hot table, and the store API has no cursor.
- Change: Not applied. Pagination belongs on the store, outside this scope.
- Status: deferred

### [NICE-TO-HAVE] Open-Closed — a new agent protocol is a silent skip
- File: `cmd/roam/up.go:428`
- Smell: `agentProviders` switches on `acp` and `pty`. `LoadDir` already rejects any other protocol, so the skip is dead today.
- Change: Not applied. Add the arm when a third protocol exists.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — discovery still scans the home skill dir
- File: `cmd/roam/up.go:445`
- Smell: `NewDiscoveryCache` is given the `--config-dir` watch root and the configured workspace roots, but no skill root. The default registry reads `~/.agents/skills`. It does not read or write `~/.roam` when `--config-dir` is set. The database path remains `<config-dir>/roam.db`.
- Change: Not applied. Global skill discovery is the current product default, not a config-dir leak.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./cmd/roam/`

`ok github.com/AliSaleemHasan/roam/cmd/roam 8.599s`

`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./internal/session/`

`ok github.com/AliSaleemHasan/roam/internal/session 0.391s`

Both packages were run after each production commit. No test file was edited. `devices revoke` still goes through `RevokeDevice`, and the package test still expects `401` after revoke.

A direct `provider add` against a local `302` to a `200` `/v1/models` exited `1` with `providers.yaml` absent (`connectivity check ... returned 302 Found`). The same command with `--api-key-env sk-live-secret` against a `200` models response exited `1` with `providers.yaml` absent (`invalid api_key_env`). A valid env name wrote the file and printed `added provider local`.

## Follow-ups
- Expose the tsnet certificate domain from transport so `roam up` can print `https://<magicdns>/pair?code=...` and pin `Origin` to that host. An unspecified listen address now stays up without minting a token. That needs a transport API, not another rewrite inside `absoluteBase`.
- No public API renames. `EngineConfig.DefaultUseWorktree` was already optional and was left as-is.
