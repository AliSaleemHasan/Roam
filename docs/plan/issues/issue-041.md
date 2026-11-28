---
id: issue-041
title: Surface interactive tsnet login URL, QR code, and startup hints
parent: null
branch: issue/issue-041
deps: []
source_tasks: [task-019]
domain: api
---

# issue-041: Surface interactive tsnet login URL, QR code, and startup hints

## Intent
Fix the first-run `roam up` stall where embedded `tsnet` logs `the state is needslogin; running startLoginInteractive` without clearly displaying the authentication URL. Watch the `tsnet` IPN bus (`BrowseToURL`) and wire `UserLogf` so `roam up` immediately prints an unmissable Tailscale login URL + terminal QR code, suppresses noisy internal `tsnet` chatter unless debug is enabled, and prints an actionable diagnostic hint if control-plane auth stalls.

## Inputs
- `internal/transport/tsnet.go`
- `cmd/roam/up.go`
- `cmd/roam/qr.go`

## Outputs
- Updated `internal/transport/tsnet.go` with `AuthURLHandler func(string)` + `UserLogf` / IPN bus `BrowseToURL` watcher and deduplicated callback invocation
- Updated `cmd/roam/up.go` printing the Tailscale login URL + QR code cleanly on first run and a helpful timeout hint if still waiting after 15s
- Unit tests in `internal/transport/tsnet_auth_test.go`

## Sub-tasks
1. Add `AuthURLHandler func(string)` and `Verbose bool` to `transport.TSNetConfig`, wire `tsnet.Server.UserLogf` (and `WatchIPNBus` for `BrowseToURL` in `ListenTLS`), and suppress verbose internal `tsnet.Server.Logf` unless `Verbose` / `ROAM_DEBUG=1`.
2. Wire `AuthURLHandler` in `cmd/roam/up.go` to print a clear `Tailscale login required` banner with the auth URL and terminal QR code (using existing `cmd/roam/qr.go`), plus a 15-second diagnostic hint if `ListenTLS` has not completed yet.
3. Add unit tests covering `AuthURLHandler` deduplication, `UserLogf` URL extraction, and timeout hint formatting.

## Acceptance criteria
- [ ] Running `roam up` with an unauthenticated `tsnet` state dir prints the `https://login.tailscale.com/...` URL and a QR code as soon as `BrowseToURL` is emitted.
- [ ] Duplicate `BrowseToURL` notifications for the same URL are deduplicated (printed once).
- [ ] Noisy internal `tsnet` debug logs are suppressed by default and re-enabled when `ROAM_DEBUG=1`.
- [ ] `go test -race ./internal/transport/... ./cmd/roam/...` and `go vet ./...` pass cleanly.

## Test strategy
Add `internal/transport/tsnet_auth_test.go` testing `AuthURLHandler` deduplication and URL extraction without requiring live Tailscale network calls; run `go test -race ./...`.
