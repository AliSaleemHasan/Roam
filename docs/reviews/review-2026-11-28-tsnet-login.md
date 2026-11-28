# Code elevation — tsnet login URL

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `internal/transport/tsnet.go`, `cmd/roam/up.go` (production diff `d72a364..HEAD` on `issue/issue-041`)

## Summary
Reviewed the login-URL diff against all 13 dimensions. `TSNetTransport` dedups `BrowseToURL` and `UserLogf` under one mutex, calls the handler only after releasing it, and cancels the IPN watch when `ListenTLS` returns. `roam up` prints the banner, URL, and QR under a print lock shared with the 15s hint. Backend `tsnet.Server.Logf` stays off unless `Verbose` or `ROAM_DEBUG=1`. Liskov and interface segregation do not apply: nothing subtypes the transport, and the new callback is one function. Open-closed does not apply: there is no variant switch. Dependency inversion does not apply as a defect: `tsnet` is the adapter, and the new branches are tested without a live tailnet. No injection, source secret, missing authz, SSRF, or unbounded query. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — the IPN watch drops setup failures
- File: `internal/transport/tsnet.go:270`
- Smell: `watchAuthURLs` returns on `LocalClient` or `WatchIPNBus` errors without a log. A canceled `Next` is a normal shutdown and should stay quiet. Setup failure is invisible, but `UserLogf` still extracts `https://login.tailscale.com/...`, and `ListenTLS` still returns the `Up` error. The official control plane also repeats the URL from `printAuthURLLoop`.
- Change: Not applied. Log non-cancel watch setup errors when verbose, and keep `ListenTLS` successful if only the side watch fails.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — non-URL user logs are discarded
- File: `internal/transport/tsnet.go:103`
- Smell: `UserLogf` is always installed, so tsnet no longer falls through to `log.Printf`. Lines that are not a login URL are dropped unless verbose. That hides the user-facing “authkey is set but ignored” status along with the noisy `needslogin` line the issue wants gone. `Server.Logf` is correctly debug-gated. Default mode still prints the login URL once through `AuthURLHandler`.
- Change: Not applied. Keep suppressing `needslogin` chatter, and surface the authkey-ignored line without enabling backend debug logs.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — the stall hint can print after ListenTLS returns
- File: `cmd/roam/up.go:315`
- Smell: `listenFinished` is set only after `ListenTLS` returns. `time.AfterFunc` can observe `false` in that gap and print the 15s hint for a startup that just finished. The callback and the flag share `listenMu`, but the flag is not set before `Stop`, and the callback does not hold the lock across the print. `FormatAuthStallHint` itself matches the frozen contract.
- Change: Not applied. Set the flag under the same mutex the callback holds from its check through the print, then `Stop` the timer.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -race -count=1 ./internal/transport/ ./cmd/roam/`

```
ok  	github.com/AliSaleemHasan/roam/internal/transport	1.164s
ok  	github.com/AliSaleemHasan/roam/cmd/roam	8.557s
```

No production code changed. Frozen tests in `internal/transport/tsnet_auth_test.go` were not edited.

## Follow-ups
None of the deferred notes need a new plan. `issue-043` still owns the Makefile shortcut and startup UX checks.
