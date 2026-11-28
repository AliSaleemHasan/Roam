# Code elevation — pair path token

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `web/src/pages/pairPath.ts`, `web/src/pages/usePairDevice.ts`, `web/src/useAppSession.ts`, and direct callers `web/src/App.tsx`, `web/src/pages/PairPage.tsx` (diff `d28dc94^..HEAD` on `issue/issue-045`)

## Summary
Reviewed the shared `/pair` parser, the hook that posts a pairing code, and the session hook that decides the first screen. Callers are `App` (session) and `PairPage` (device hook). Liskov and interface segregation do not apply: there is no subtype and no fat interface. Open-closed does not apply: one path shape, not a variant switch that is already wrong. The dominant risk was a path token concatenated into a URL. That does not happen. `readPairPath` accepts only `/pair`, `/pair/`, or one `[A-Za-z0-9_-]+` segment, and `pairDevice` posts that segment as JSON to the fixed path `/api/v1/pair`. The same parser is what skips `getMe` on `/pair/<token>`, so the first screen is the pair screen. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — an older pair response can still finish pairing
- File: `web/src/pages/usePairDevice.ts:136`
- Smell: The `pairDevice` success path checks `mountedRef` only. It does not remember which `effectiveCode` or `attempt` started the POST. A popstate from `/pair/<token-a>` to `/pair/<token-b>` keeps `PairPage` mounted, starts a second POST, and can still run `onPaired` for the first result. `completePairing` then replaces the URL with `/`. The same gap already existed for `/pair?code=` changes. One in-flight token, which is what the tests cover, still posts once and pairs.
- Change: Not applied. Ignore the result unless its attempt key is still current. That is a race guard, not a swallowed error on the single-token path.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — every `getMe` failure becomes the pair screen
- File: `web/src/useAppSession.ts:128`
- Smell: The session effect's `.catch` has no error argument. A 401, a 500, and a transport failure all set `{ kind: "pair" }`. After `completePairing`, a failed follow-up `getMe` can replace the paired session with the pair screen. This predates the path token. On a pair URL the recovery screen is the one the issue asks for, and `usePairDevice` still formats a typed `ApiError` once a code is posted.
- Change: Not applied. A distinct offline session kind would be a new screen, not a local refactor of the path rule.
- Status: deferred

### [NICE-TO-HAVE] Testability — clearing the me cache does not stop an in-flight write
- File: `web/src/useAppSession.ts:39`
- Smell: `clearMeCache` nulls `meCache` and `inFlightMe`, but the promise already started still assigns `meCache` in its `then`. A slow `getMe` from before pairing can put the previous device back for up to 30 seconds, and the `/` effect will adopt it. The cache has a TTL and singleflight. Hitting it takes a second navigation onto `/pair/<token>` while that request is in flight. `App` tests fake `fetch` at the boundary, so the path rule stays testable.
- Change: Not applied. A generation token on the cache write would only close that window.
- Status: deferred

## Tests
`cd web && npm test -- src/pages/PairPathToken.test.tsx src/pages/PairPage.test.tsx`

```
✓ src/pages/PairPage.test.tsx (4 tests) 141ms
✓ src/pages/PairPathToken.test.tsx (2 tests) 151ms

Test Files  2 passed (2)
     Tests  6 passed (6)
```

No production file was edited. Tests were not modified.

## Follow-ups
- `PairPage` still tells a missing-code visitor that the QR must end in `/pair?code=`. That screen is only shown when both the path segment and the query are empty, and `?code=` still pairs. Mentioning `/pair/<token>` belongs with the QR change, not this reader.
- Splitting "not paired" from "daemon unreachable" in `useAppSession` needs a plan if the phone should leave the pair screen for outages.
