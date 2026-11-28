# Roam QR & URL Pairing Fix Plan

## Problem Statement

Connecting a phone or browser to `roam up` via the printed QR code or pairing URL fails with `401 Unauthorized` / `"Missing pairing code"` even when the user supplies the code in the URL. Live investigation of the repository and a real `roam up --lan --bind-lan` run identified four compounding defects:

1. **`GET /api/v1/me` JSON type mismatch (`int64` vs `string`)**: `internal/server/router.go` encodes `MeResponse.PairedAt` as a JSON number (`int64`), while `web/src/api/client.ts` (`parseMeResponse`) calls `readRequiredString(data, "paired_at")` and throws on every `200 OK` response. `web/src/useAppSession.ts` catches any error from `readCachedMe()` and forces `session = { kind: "pair" }` at `/` (no code in the URL), bouncing newly paired users straight back to `"Missing pairing code"`.
2. **Unconditional `Secure: true` device cookie over HTTP LAN**: `internal/auth/pairing.go` hardcodes `Secure: true` on the `roam_device` cookie. In `--lan --bind-lan` mode (`http://<lan-ip>:<port>`), browsers and HTTP clients refuse to store or send a `Secure` cookie over plain HTTP. `POST /api/v1/pair` returns `200 OK` and burns the single-use token, the cookie is dropped, `GET /api/v1/me` returns `401 Unauthorized`, and retrying the URL fails because the token is already consumed.
3. **Stale embedded PWA (`internal/webui/dist`)**: The embedded PWA bundle predated `issue-045` (`readPairPath`), so `bin/roam` printed `/pair/<token>` URLs while serving an older PWA that only checked `?code=`. In addition, `PairPage.tsx` and `internal/auth/pairing.go` still mention `/pair?code=` and provide no manual code input fallback.
4. **Missing full cookie-jar pairing E2E test**: Unit tests mocked `paired_at` as a string and tested `HandlePair` without verifying a real `POST /api/v1/pair` -> `http.CookieJar` -> `GET /api/v1/me` flow against both plain HTTP (`--lan`) and HTTPS (`tsnet`).

## Tasks

| id | title | domain | deps |
|---|---|---|---|
| task-022 | Fix HTTP LAN device cookie Secure flag and pairing error copy | api | — |
| task-023 | Fix /api/v1/me paired_at parsing, session error handling, and PairPage UX | ui | — |
| task-024 | Rebuild embedded PWA and add full cookie-jar pairing E2E verification | test | task-022, task-023 |

### task-022: Fix HTTP LAN device cookie Secure flag and pairing error copy
- **Domain**: `api`
- **Dependencies**: none
- **Scope**:
  - Add an opt-in `InsecureCookie bool` (default `false`, preserving `Secure: true` by default) to `auth.PairingConfig` in `internal/auth/pairing.go`.
  - Pass `InsecureCookie: opts.lan` when constructing `auth.PairingService` in `cmd/roam/up.go` so Tailscale HTTPS always issues `Secure: true` cookies while dev `--lan` HTTP listeners issue cookies browsers accept over `http://<lan-ip>:<port>`.
  - Update the empty-code error message in `internal/auth/pairing.go` to reference `/pair/<token>` (matching `issue-046`).
  - Add unit tests in `internal/auth/middleware_test.go` verifying `Secure: true` by default and `Secure: false` only when `InsecureCookie: true`.

### task-023: Fix /api/v1/me paired_at parsing, session error handling, and PairPage UX
- **Domain**: `ui`
- **Dependencies**: none
- **Scope**:
  - Update `parseMeResponse` in `web/src/api/client.ts` to accept `paired_at` as either a finite Unix timestamp `number` (seconds or milliseconds) or a non-empty `string`, normalizing it to an ISO timestamp string.
  - Update `web/src/useAppSession.ts` so `completePairing` does not lose the paired state on an immediate `/api/v1/me` check, and only falls back to `{ kind: "pair" }` on `ApiError` with HTTP `401` rather than swallowing parse/network errors as missing-code redirects.
  - Update `web/src/pages/PairPage.tsx` copy to reference `/pair/<token>` (and `?code=`) and provide a manual pairing-code input form when `state.kind === "missing-code"` so users can paste a token directly without re-scanning.
  - Add Vitest unit tests covering numeric `paired_at` parsing, `useAppSession` post-pair stability, and manual code submission on `PairPage`.

### task-024: Rebuild embedded PWA and add full cookie-jar pairing E2E verification
- **Domain**: `test`
- **Dependencies**: `task-022`, `task-023`
- **Scope**:
  - Rebuild `web/dist` and copy into `internal/webui/dist` via `make build-pwa` so `bin/roam` embeds the updated PWA with `readPairPath` and the `paired_at` fix.
  - Add an end-to-end Go test (`cmd/roam/pair_e2e_test.go`) that boots `roam up --lan --bind-lan`, extracts the printed `/pair/<token>` URL, verifies the embedded PWA serves the path-aware bundle, submits `POST /api/v1/pair` through a real `net/http/cookiejar.Jar` over plain HTTP, and confirms `GET /api/v1/me` returns `200 OK` with the paired device identity.
  - Verify `POST /api/v1/pair` over non-LAN (HTTPS default) still sets the `Secure` cookie attribute.
