# roam — Zero-Friction Startup & Phone Testing Plan

## 1. Executive summary and problem statement
Starting `roam up` for the first time currently stalls silently at `the state is needslogin; running startLoginInteractive` without surfacing the interactive Tailscale login URL, forcing users to manually mint a `TS_AUTHKEY`. Meanwhile, `roam up --lan` binds strictly to loopback (`127.0.0.1:0`), making it impossible to test the PWA on a phone over local Wi-Fi without Tailscale. We will fix interactive `tsnet` login URL/QR surfacing in `roam up`, add phone-reachable LAN testing (`--lan --bind-lan` with auto-detected private IPv4, dual laptop/phone URLs, and multi-origin dev allowlisting), and add one-command `Makefile` shortcuts with tests.

Non-goals:
- No weakening of default Tailscale mode security (Tailscale Funnel stays permanently disabled; default mode stays strict single-origin + WhoIs).
- No wildcard `0.0.0.0` binding in default (non-`--lan`) mode.
- No bypass of pairing or device authentication in LAN testing mode.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Interactive `tsnet` login UX | Watch IPN bus / `UserLogf` for `BrowseToURL`, print clear URL + QR + progress/timeout hint | Auto-open browser via `xdg-open`/`open` flag | Unblocks first-run `roam up` without requiring `TS_AUTHKEY` |
| Phone-reachable `--lan` testing | `--bind-lan` + `--addr` flags, auto-detected LAN IPv4, phone QR + laptop URL, dev multi-origin allowlist | mDNS (`roam.local`) advertisement | Lets a developer test laptop + phone on the same Wi-Fi in one command |
| One-command dev UX & tests | `make dev` / `make dev-phone` targets + unit/CLI tests | Automated mobile Playwright LAN E2E | Makes local testing repeatable and prevents regressions |

## 3. System architecture
The change spans `internal/transport/` (`tsnet.go`, `lan.go`), `cmd/roam/up.go`, `internal/server/` (origin allowlist for dev mode), and `Makefile`.

```mermaid
flowchart LR
  CLI[cmd/roam/up.go] -->|default mode| TSNet[internal/transport/tsnet.go]
  TSNet -->|WatchIPNBus BrowseToURL| AuthPrompt[Print Auth URL + QR to stderr]
  CLI -->|--lan --bind-lan| LAN[internal/transport/lan.go]
  LAN -->|Auto-detect LAN IPv4| Announce[Print Laptop URL + Phone LAN QR]
  CLI -->|AllowedOrigins| Server[internal/server Router + WSHub]
```

Trust boundaries:
- Default mode (`roam up`): Tailscale WireGuard + WhoIs + strict Tailscale MagicDNS origin.
- Dev LAN mode (`roam up --lan --bind-lan`): Explicit opt-in dev warning logged on startup; pairing code + device token still required; CORS/WS origins restricted to the bound loopback + detected private LAN IP (never `*`).

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Interactive Tailscale auth | `tsnet.Server.LocalClient().WatchIPNBus` + `UserLogf` | Requiring `TS_AUTHKEY` env var | Official Tailscale `tsnet` pattern; zero manual admin-console key creation |
| LAN phone reachability | Explicit `--bind-lan` flag + Go `net.Interfaces()` private IPv4 detection | Always binding `0.0.0.0` on `--lan` | Keeps `--lan` loopback-safe by default while making phone testing one flag away |
| Dev origin matching | Explicit `AllowedOriginHosts []string` (loopback + LAN IP) | Wildcard `*` origin in dev mode | Preserves CSRF/WS origin protection even during local phone testing |

## 5. Data models
No database schema changes. Configuration/runtime structs updated:
- `transport.TSNetConfig`: optional `AuthURLHandler func(url string)` callback + `Verbose bool`.
- `transport.LANConfig`: `BindLAN bool`, `Addr string`; `LANTransport.LANIPv4() string`.
- `server.RouterConfig` / `server.WSHubConfig`: support `AllowedOriginHosts []string` alongside existing `AllowedOriginHost string` (backwards-compatible).

```mermaid
erDiagram
  UP_OPTIONS {
    bool lan
    bool bind_lan
    string addr
    string dev_proxy
  }
  TRANSPORT_ENDPOINTS {
    string listen_addr
    string local_url
    string phone_url
  }
  UP_OPTIONS ||--|| TRANSPORT_ENDPOINTS : resolves
```

## 6. API and event contracts
No public HTTP endpoint path or payload changes.
- CLI flags added to `roam up`:
  - `--bind-lan` (bool, default `false`, requires `--lan`): bind on private LAN interface so a phone on the same Wi-Fi can connect.
  - `--addr` (string, optional, requires `--lan`): explicit `host:port` (e.g., `:7420`).
- Startup stderr/stdout contract:
  - When `tsnet` enters `NeedsLogin`, prints `Tailscale login required — open this URL:` + `<BrowseToURL>` + terminal QR code immediately.
  - When `--lan --bind-lan` starts, prints `Laptop: http://127.0.0.1:<port>`, `Phone: http://<lan-ip>:<port>`, pairing code, and QR code pointing to the phone URL.

## 7. Errors and resilience
- If `tsnet` fails to reach Tailscale control within 15s during `NeedsLogin`, log a clear diagnostic hint (check internet/VPN/firewall or pass `TS_AUTHKEY`).
- If `--bind-lan` is passed without `--lan`, fail fast with a clear usage error (never widen default Tailscale mode).
- If no private IPv4 interface is found under `--bind-lan`, fall back with a clear error explaining that no active Wi-Fi/LAN interface was detected.

## 8. Testing
- Unit tests (`internal/transport/transport_test.go`): test `AuthURLHandler` invocation / `UserLogf` wiring, private IPv4 selection, and `--bind-lan` validation.
- Server/origin tests (`internal/server/`): verify multi-origin allowlist accepts both `127.0.0.1:<port>` and `<lan-ip>:<port>` and rejects foreign origins.
- CLI tests (`cmd/roam/up_test.go`): verify `--bind-lan` flag validation, dual laptop/phone URL announcement, and `go test -race ./...` + `go vet ./...`.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-019 | Surface interactive tsnet login URL, QR code, and startup diagnostics | — | `internal/transport/tsnet.go`, `cmd/roam/up.go` |
| task-020 | Add phone-reachable LAN testing mode with auto LAN IP and multi-origin allowlist | — | `internal/transport/lan.go`, `internal/server/`, `cmd/roam/up.go` |
| task-021 | Add Makefile dev-phone shortcut and end-to-end startup UX tests | task-019, task-020 | `Makefile`, `cmd/roam/up_test.go`, `internal/transport/transport_test.go` |

## 10. Security and compliance
- Default `roam up` remains Tailscale-only with Funnel permanently disabled (`ErrFunnelDisabled`).
- `--bind-lan` requires explicit `--lan`, prints a prominent dev-only security warning, keeps pairing + device tokens enforced, and never allows wildcard `*` CORS/WS origins.

## 11. Rollout and operations
- Build via `make build-pwa` or start dev testing via `make dev-phone`.
- Zero database migrations; rollback by reverting the 3 issue commits.
