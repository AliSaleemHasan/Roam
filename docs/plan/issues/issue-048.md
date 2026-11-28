---
id: issue-048
title: Fix /api/v1/me paired_at number parsing, session fallback, and manual code entry
parent: null
branch: issue/issue-048
deps: []
source_tasks: [task-023]
domain: ui
---

# issue-048: Fix /api/v1/me paired_at number parsing, session fallback, and manual code entry

## Intent

The Go server returns `MeResponse.paired_at` as a JSON number (`int64` Unix seconds), but `web/src/api/client.ts` (`parseMeResponse`) requires a string and throws on every `200 OK` response from `GET /api/v1/me`. `web/src/useAppSession.ts` catches that parse error and forces `session = { kind: "pair" }` after replacing the URL with `/`, bouncing every paired device back to `"Missing pairing code"`.

Fix `parseMeResponse` to accept numeric Unix timestamps as well as strings, keep `useAppSession` from silently treating non-401 errors as unauthenticated, update `PairPage.tsx` copy for `/pair/<token>`, and add a manual pairing-code input form when no code is in the URL.

## Inputs

- `docs/plan/pair-fix-plan.md`
- `internal/server/router.go` (`MeResponse` JSON contract)
- `web/src/api/client.ts`
- `web/src/useAppSession.ts`
- `web/src/pages/PairPage.tsx`
- `web/src/pages/usePairDevice.ts`

## Deliverables

- Update `parseMeResponse` in `web/src/api/client.ts` to accept `paired_at` as either a finite `number` (Unix seconds or milliseconds, converted to ISO string) or a non-empty `string`.
- Update `web/src/useAppSession.ts` so `completePairing` retains the paired session cleanly and `readCachedMe()` only redirects to `{ kind: "pair" }` when the server returns `401 Unauthorized` (`ApiError` with `status === 401`).
- Update `web/src/pages/PairPage.tsx` missing-code guidance to reference `/pair/<token>` and render a form allowing the user to paste a pairing code (or full `/pair/<token>` URL) and submit it directly.
- Add Vitest unit tests in `web/src/` covering numeric `paired_at` parsing, `useAppSession` post-pair behavior, and manual code submission in `PairPage`.

## Acceptance Criteria

- [ ] `getMe()` succeeds when `/api/v1/me` returns `{"device_id":"...","tailscale_user":"...","paired_at":1795898510}` (numeric Unix seconds) as well as ISO string `paired_at`.
- [ ] Completing pairing transitions to the authenticated workspace and stays paired without bouncing back to `PairPage`.
- [ ] Opening `/pair` without a token shows updated `/pair/<token>` instructions and lets the user paste a code (or full pair URL) to pair.
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.
