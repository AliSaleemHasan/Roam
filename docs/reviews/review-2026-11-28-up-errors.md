# Code elevation — roam up errors

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `cmd/roam/up.go`, `cmd/roam/up_error.go` (diff `b94adad..HEAD` on `issue/issue-044`)

## Summary
Reviewed the `roam up` next-action wrapper and the call sites that print flag, serve, announce, QR, and discovery failures. Liskov and interface segregation do not apply: there is no new subtype and no fat interface. Open-closed does not apply: the known failures are a closed list of sentences, not a variant interface that is already wrong. Dependency inversion is not a blocker: `cmd/roam` tests call `WrapUpError`, `absoluteBase`, `listenOrigins`, and `runCmd` directly. Single responsibility holds: `up_error.go` only classifies and prints; `runUp` still owns the exit code. Hints are fixed sentences. Unknown errors are returned unchanged, so no MagicDNS name, auth key, pairing token, or account email is added. `errors.Is` still sees the original error because the hint is attached with `%w` only at print time. The `:443` announce failure is still logged and not returned, which keeps the tailnet listener up without minting a pairing URL. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — the first substring picks the next action
- File: `cmd/roam/up_error.go:22`
- Smell: `upNextAction` returns on the first `strings.Contains` hit. `duplicateCertificateRefusal` is true for any lowercased `retry after`, not only a Let's Encrypt duplicate-certificate refusal. `qr:` and `discovery:` are matched on the whole error, so a fatal `serveUp` error that merely contains those characters is told `The server can still be running.` An earlier phrase also hides a later one. The original text is still wrapped with `%w` and printed, and the issue names these substrings, including `retry after` on its own. This is not a swallowed error, an injection sink, or a new secret.
- Change: Not applied. Requiring both a certificate phrase and a rate-limit phrase, and attaching the "still running" sentence only in `writeUpPartError`, would change copy the issue asked for. Frozen tests do not cover those branches.
- Status: deferred

### [NICE-TO-HAVE] DRY — the Tailscale-login sentence is copied
- File: `cmd/roam/up_error.go:25`
- Smell: `remote address required` and `requires --owner` both return `Pass --owner with the Tailscale login, not the machine name.` The two failures are different. The sentence is the same policy copy, not a second authz check. `BootstrapOwner` still decides who the owner is.
- Change: Not applied. One shared constant would only remove drift. Behavior is already the same on both branches.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./cmd/roam/ -run 'TestUpOwnerLookup|TestUpListenAddr443|TestUpHTTPSAdmin|TestUpBindLAN|TestUpAddrWithoutLAN|TestUpLANWithoutOwner|TestUpNoPrivateLAN'`

```
ok  	github.com/AliSaleemHasan/roam/cmd/roam	0.013s
```

No production file was edited. `cmd/roam/up_errors_test.go` and the other tests were not modified.

## Follow-ups
- `transport.ErrOwnerMismatch` still includes both login strings in the error that `writeUpError` prints. The wrapper does not add them. Removing the logins belongs in `internal/transport/owner.go`, outside this diff.
- A real Let's Encrypt `retry after` body is intentionally untested. Tightening that match needs a plan, not a local refactor, while `up_errors_test.go` stays frozen.
