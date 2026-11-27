# Code elevation — websocket hub

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `internal/server/ws_hub.go`, `internal/server/ringbuffer.go`, `internal/server/ws_sendlimit_unix.go`, `internal/server/ws_sendlimit_other.go`, `go.mod`

## Summary
Reviewed the session websocket hub, the 500-event ring, and the accepted-socket send cap against all 13 dimensions. Liskov and interface segregation do not apply: `sendLimitWriter` only customizes `Hijack` so the TCP send buffer can be capped, and there is no fat interface with dummy methods. Open-closed does not apply: the two client frame types are a fixed pair, not a variant hierarchy. A hot cursor still replays from the ring with no query. An older cursor still calls `ListEventsAfter` once, the store closes the rows before it returns, and that call is not held across a socket write. `coder/websocket` stays the only websocket library. The upgrade chain is still WhoIs, then the device cookie (missing cookie is 401), then Origin (mismatch is 403). The dominant risk was the reconnect cursor.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [MUST-FIX] Performance & data access — a full replay page was followed by newer frames
- File: `internal/server/ws_hub.go:136`
- Smell: `ListEventsAfter` is capped at the 500-event ring. The writer then drained the live queue on the same socket. The client cursor is the highest id it applies, so one newer frame moved `after` past every event the page did not include.
- Change: A SQLite page of `ringCapacity` events is truncated. `writeLoop` sends those replay frames, writes `resync.required`, and returns without reading the live queue. The next connection makes one `ListEventsAfter` (or a ring hit) from the last applied id. A page that marshals to zero frames does not resync, so it cannot spin. A ring hit is not truncated: `RingBuffer.After` already means every newer published event is still in the window.
- Status: applied (`45dadbeba11cac73412a6d24f832f44790915533`)

### [MUST-FIX] DRY and KISS — live frames used the session sequence as the event id
- File: `internal/server/ws_hub.go:73`
- Smell: `forwardLive` subscribed to `SessionEngine` and put `LiveEvent.Seq` in the frame `id`. `events.id` is the AUTOINCREMENT cursor; `seq` is a separate per-session counter. The engine subscription also dropped a frame when its buffer was full and never set the client overflow flag, so the socket could stay open with a hole and no `resync.required`. `Publish` already stores the row id, appends the ring, and uses the 256-frame queue.
- Change: Removed `forwardLive`. Fan-out is `Publish` only. No public API rename. `WSHubConfig.Engine` remains for `permission.reply` → `ResolvePermission`.
- Status: applied (`a87d9220dcb5f7e50d863282bb4252b5bcce2116`)

### [NICE-TO-HAVE] Performance & data access — idle session rings are kept for the process lifetime
- File: `internal/server/ws_hub.go:201`
- Smell: `ringForLocked` inserts a ring and nothing deletes it. Each ring is capped at 500 events, but the map of session ids is not. This is the replay window, not an unbounded derived cache: dropping it when the last client leaves would miss the hot reconnect.
- Change: Not applied. An idle TTL needs a product ceiling; the 500-event cap stays.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — a failed permission reply is invisible
- File: `internal/server/ws_hub.go:177`
- Smell: `ResolvePermission` errors are discarded. The client has no error frame distinct from a dropped socket. A store failure on replay closes the upgraded socket through `shutdown` instead of pretending the page was empty.
- Change: Not applied. The current client protocol has `pong` and `resync.required`, not a permission error type.
- Status: deferred

### [NICE-TO-HAVE] DRY and KISS — a publish during the SQLite read can repeat an id
- File: `internal/server/ws_hub.go:122`
- Smell: The client is registered before `ListEventsAfter` returns, so a row that commits during that read can be both in the page and in the live queue. Registering afterward would drop a row that landed between the read and the subscribe. The web client ignores an id it has already applied.
- Change: Not applied. Same-id duplicates are safe; the truncated page does not continue into that queue.
- Status: deferred

### [NICE-TO-HAVE] Security anti-patterns — library origin verification is disabled
- File: `internal/server/ws_hub.go:115`
- Smell: `InsecureSkipVerify` skips `coder/websocket`'s own origin check. `upgradeHandler` runs `OriginMiddleware` before `Accept`, and that middleware is what returns 403. The skip is required when the allowed origin host is not the request host. Reordering the middleware would open the upgrade.
- Change: Not applied. The cookie and origin tests still require 401 and 403 from this chain.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 ./internal/server/` — passed (`ok github.com/AliSaleemHasan/roam/internal/server` 2.246s).

`PATH="/home/ash/.local/go/bin:$PATH" go test -count=1 -race ./internal/server/ -run 'TestWS'` — passed (`ok github.com/AliSaleemHasan/roam/internal/server` 6.423s).

No test files were edited. `coder/websocket`, the 500-event ring, the 256-frame queue, Origin 403, and the missing-cookie 401 are unchanged.

Throwaway programs, not committed:

- 501 SQLite events, `after=0`: the first socket returned those first 500 ids and then `resync.required`. Reconnect from the 500th id returned only the 501st and no second resync. Exactly 500 events: one resync, then a reconnect that stayed quiet for 250ms. Output: `OK 501-page-then-tail and exact-500-quiet`.
- An engine chunk persisted as `seq=1`, `events.id=2` (another session had already taken id 1). The open socket received nothing for 400ms. `Publish` of that stored row delivered `id=2`. Output: `OK no seq frame; publish id=2 seq=1`.

## Follow-ups
- `internal/session/batcher.go` drops the ids returned by `AppendEvents`. After that flush it should call `WSHub.Publish` with those rows. Until then, a live agent chunk shows up on the next connect through `ListEventsAfter`, not on a socket that is already open. That call is outside this scope.
- No public API renames.
