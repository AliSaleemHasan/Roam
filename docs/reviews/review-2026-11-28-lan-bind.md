# Code elevation — LAN bind

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `internal/transport/lan.go`, `internal/auth/origin.go`, `internal/server/router.go`, `internal/server/ws_hub.go`, `cmd/roam/up.go` (diff `a7cd933..HEAD` on `issue/issue-042`)

## Summary
Reviewed the `--bind-lan` / `--addr` listen path, private IPv4 selection, the laptop/phone announcement, and the multi-host Origin check against all 13 dimensions. Liskov and interface segregation do not apply: `staticWhoIs` still implements `WhoIs` in full, and `AllowedOriginHosts` is an extra config field, not a fat interface with dummy methods. Open-closed does not apply: virtual-interface prefixes are a fixed list, not a variant interface that is already wrong. Dependency inversion is not a blocker: `cmd/roam` and `internal/transport` tests call the real listener. No new SQL, no unbounded list, and `DetectPrivateIPv4` runs once at startup. Mutating HTTP and WebSocket upgrades still require one exact Origin host match; an empty allowlist still falls back to the request Host; `*` is not a wildcard. Default Tailscale mode still passes a single `AllowedOriginHost`. `--bind-lan` without `--lan` returns before `Listen`. No MUST-FIX was applied.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] DRY — the phone host is assembled twice
- File: `cmd/roam/up.go:374`
- Smell: `listenOrigins` and `announceBindLAN` each split `hostport`, reject a blank LAN IP, and build `127.0.0.1:<port>` plus `<lan-ip>:<port>`. The allowlist also adds `localhost:<port>`. They agree today. A later edit to only one of them can print a phone URL the middleware rejects, or allow an origin the banner never shows. This is repeated glue around one startup invariant, not a second authz implementation. `OriginMiddleware` remains the only match.
- Change: Not applied. One helper that returns the port, the laptop host, and the phone host would remove the drift. Behavior is already aligned, and the frozen CLI test locks the banner text.
- Status: deferred

### [NICE-TO-HAVE] Testability — interface preference is an ambient scan
- File: `internal/transport/lan.go:178`
- Smell: `DetectPrivateIPv4` calls `net.Interfaces` and `net.InterfaceAddrs` directly and skips a per-interface `Addrs` error. `ifaceScore` rewards `FlagUp`, broadcast, and a non-virtual name, but not `FlagRunning`. An administratively up interface with a stale address can tie or beat the interface that has carrier. `lan_bind_test.go` only requires some private IPv4 that is assigned locally, so a wrong preference still passes when that address is private. On this machine the score still selects `wlp4s0` (`192.168.1.69`) over docker bridges, `nordlynx`, and `tailscale0`.
- Change: Not applied. Injecting an interface lister would make the ranking testable without changing the address the frozen test already accepts. `FlagRunning` is a heuristic tweak, not a swallowed security check.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a failed phone QR still counts as ready
- File: `cmd/roam/up.go:413`
- Smell: `announceBindLAN` prints `Laptop:` and `Phone:` and then logs `renderPairingQR` and returns nil. The same pattern in `announceUp` was already deferred. The URLs stay usable; the ASCII code is missing. Startup does fail closed when the port cannot be split or the LAN IP is empty, and when `GenerateToken` fails.
- Change: Not applied. Failing the daemon after the URLs are printed is worse than a stderr note.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -race -count=1 ./internal/transport/ ./internal/server/ ./internal/auth/ ./cmd/roam/`

```
ok  github.com/AliSaleemHasan/roam/internal/transport  1.140s
ok  github.com/AliSaleemHasan/roam/internal/server     6.952s
ok  github.com/AliSaleemHasan/roam/internal/auth       1.210s
ok  github.com/AliSaleemHasan/roam/cmd/roam            7.373s
```

No production file was edited. No test file was staged. `lan_bind_test.go` and `up_lan_test.go` were not modified.

## Follow-ups
- The device cookie is always `Secure`. `http://127.0.0.1` is a secure context, so the laptop can store it. `http://<lan-ip>` is not, so a phone browser drops the pairing cookie and the session never sticks. Changing that is a dev-only cookie exception or LAN TLS in `internal/auth/pairing.go`, not a refactor of these five files. The default must stay `Secure` so `TestPairingService_PairSuccessSetsSecureCookieAndBurnsToken` still passes.
- `BindLAN` listens on `0.0.0.0` (`tcp4`), so the dev server is also reachable on VPN, Tailscale, and bridge addresses. The issue and `TestBindLANSelectsPrivateIPv4` require that wildcard. Binding only the detected LAN IP plus loopback would need a change to that frozen test.
- No public API renames. `OriginMiddleware` is now variadic and still accepts a single host. `AllowedOriginHost` is unchanged and is unioned with `AllowedOriginHosts`.
