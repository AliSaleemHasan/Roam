---
id: issue-042
title: Add phone-reachable LAN testing mode with auto IP and multi-origin
parent: null
branch: issue/issue-042
deps: []
source_tasks: [task-020]
domain: api
---

# issue-042: Add phone-reachable LAN testing mode with auto IP and multi-origin

## Intent
Make local testing on both laptop and phone effortless without Tailscale by adding `--bind-lan` and `--addr` flags to `roam up --lan`. Auto-detect the laptop's private LAN IPv4 (e.g., `192.168.x.x`), print both the laptop loopback URL and the phone LAN URL + scannable QR code, and allow both loopback and the detected LAN IP in `server.NewRouter` and `server.NewWSHub` origin checks while keeping default Tailscale mode strictly single-origin.

## Inputs
- `internal/transport/lan.go`
- `internal/server/router.go` and `internal/server/ws_hub.go` (origin allowlist)
- `cmd/roam/up.go`

## Outputs
- Updated `internal/transport/lan.go` with private IPv4 interface detection (`DetectPrivateIPv4()`) and `BindLAN` support (`0.0.0.0:<port>` with dev security warning)
- Updated `internal/server/` router & WebSocket hub supporting `AllowedOriginHosts []string` (preserving backwards-compatible `AllowedOriginHost string`)
- Updated `cmd/roam/up.go` accepting `--bind-lan` and `--addr` (validated to require `--lan`), announcing both `Laptop:` and `Phone:` URLs with a QR code pointing to the phone LAN URL
- Unit tests in `internal/transport/lan_bind_test.go` and `cmd/roam/up_lan_test.go`

## Sub-tasks
1. Add `DetectPrivateIPv4()` and `BindLAN` support in `internal/transport/lan.go` (defaulting to loopback `127.0.0.1:0` when `BindLAN` is false, and `0.0.0.0:7420` or explicit `Addr` when `BindLAN` is true).
2. Extend `server.RouterConfig` and `server.WSHubConfig` with `AllowedOriginHosts []string` so `--lan --bind-lan` allows both `127.0.0.1:<port>`/`localhost:<port>` and `<lan-ip>:<port>` while rejecting any other origin.
3. Wire `--bind-lan` and `--addr` in `cmd/roam/up.go` (rejecting them if `--lan` is false) and print both laptop and phone URLs + QR code for the phone URL.

## Acceptance criteria
- [ ] `roam up --bind-lan` without `--lan` exits with a clear validation error and never binds a wildcard address in default mode.
- [ ] `roam up --lan --bind-lan` binds a reachable port, prints both `Laptop: http://127.0.0.1:<port>` and `Phone: http://<lan-ip>:<port>`, and renders a QR code for the phone URL.
- [ ] HTTP API and WebSocket origin checks accept both `http://127.0.0.1:<port>` and `http://<lan-ip>:<port>` in `--bind-lan` mode and reject foreign origins (403).
- [ ] `go test -race ./...` and `go vet ./...` pass cleanly.

## Test strategy
Add `internal/transport/lan_bind_test.go` and `cmd/roam/up_lan_test.go` testing flag validation, private IPv4 selection, dual URL announcement, and multi-origin allow/deny behavior.
