# Code elevation — pair QR and path URL

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `cmd/roam/qr.go` and the pair URL functions in `cmd/roam/up.go` (`pairTokenURL`, `announceUp`, `announceBindLAN`), diff `a183aa1..HEAD` on `issue/issue-046`

## Summary
Reviewed the half-block QR renderer and the two announce paths that print and encode `{base}/pair/{token}`. Liskov and interface segregation do not apply: there is no subtype and no interface. Open-closed does not apply: one path shape, not a variant switch. Dependency inversion is not a blocker: `renderPairingQR` and `pairTokenURL` are pure, and `cmd/roam` tests call the renderer and the real `roam up` process. The dominant risk was a path token the page cannot read, or a matrix that no longer matches the encoder. Neither happens. `GenerateToken` returns 32 bytes of `base64.RawURLEncoding` (`[A-Za-z0-9_-]`, no padding), which is one segment for the issue-045 reader. Both announce paths pass that token and an origin with no path or query (`absoluteBase`, or `http://` plus `net.JoinHostPort`). The renderer keeps quiet zone 4, level M, and one column per module. On this machine `wcwidth` of `█`, `▀`, and `▄` is 1 in `en_US.UTF-8`, so an 81-byte level-M symbol is 45 columns. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — a failed QR is logged and then ignored
- File: `cmd/roam/up.go:457`
- Smell: `announceBindLAN` and `announceUp` (`up.go:477`) print the path URL, then on `renderPairingQR` failure call `writeUpPartError` and return nil. The art can be missing while startup still succeeds. Stderr still gets the `qr:` text. The same choice was already deferred: stopping the daemon after the URL is printed is worse than a note, and the new path line is on stdout before the QR is drawn. `GenerateToken`, a bad listen address, and an empty LAN IP still fail the command.
- Change: Not applied. Returning the QR error would take the server down after a usable link was printed.
- Status: deferred

### [NICE-TO-HAVE] DRY — the path join does not repeat the segment rule
- File: `cmd/roam/up.go:431`
- Smell: `pairTokenURL` concatenates `base + "/pair/" + token`. It does not reject an empty token, a second slash, or a `?`. The only producer is `GenerateToken`, whose alphabet is already one `[A-Za-z0-9_-]+` segment, and both callers pass an origin. A later token alphabet that contains `/` or `=` would print a URL the page treats as no code. That input is not reachable today. The query form this diff replaced had the same trust in the generator.
- Change: Not applied. A segment check would not change any URL these callers print. `url.JoinPath` would escape a token the generator cannot emit.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./cmd/roam/`

```
ok  	github.com/AliSaleemHasan/roam/cmd/roam	6.120s
```

No production file was edited. Tests were not modified.

## Follow-ups
- `cmd/roam/up_error.go` still tells a `:443` failure to open the `https://roam.<tailnet>.ts.net/pair?code=` line. `internal/auth/pairing.go` still says the link must contain `/pair?code=`. Both are outside this diff. The issue freezes `cmd/roam/up_error_guide_test.go`, so the next-action sentence is not a local edit here.
- A base longer than the measured `https://roam.example.ts.net` can still wrap the printed line, and a much longer payload can push the level-M symbol past 80 columns. The 81-byte case this issue locks stays at 45. Changing token length or error correction needs a plan.
