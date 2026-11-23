---
id: issue-029
title: Scaffold React, TypeScript, Vite, and Tailwind PWA shell with pairing
parent: null
branch: issue/issue-029
deps: [issue-028]
source_tasks: [task-013]
domain: ui
---

# issue-029: Scaffold React, TypeScript, Vite, and Tailwind PWA shell with pairing

## Intent
Create the fast, mobile-first React + TypeScript + Vite + Tailwind PWA in `web/` with PWA manifest, typed API client, QR pairing screen (`/pair?code=...`), and clean responsive mobile shell.

## Inputs
- `docs/plan/plan.md` §3, §6
- `issue-028` (`internal/server/`)

## Outputs
- `web/package.json`, `web/vite.config.ts`, `web/src/api/client.ts`, `web/src/pages/PairPage.tsx`, `web/public/manifest.webmanifest`

## Sub-tasks
1. Initialize `web/` with Vite, React, strict TypeScript (`noImplicitAny`, `strict`), Tailwind CSS, Vitest, and installable PWA manifest.
2. Implement typed REST client parsing `/api/v1/*` payloads, attaching `Idempotency-Key` UUIDs on mutating `POST` requests, and decoding RFC 9457 errors.
3. Build `/pair` auto-pairing screen consuming `?code=` from the scanned QR URL, showing loading/error states, and redirecting to the main shell once paired.

## Acceptance criteria
- [ ] `npm run build` produces hashed static assets in `web/dist/` and `tsc --noEmit` exits 0 with zero `any`.
- [ ] Opening `/pair?code=<token>` posts to `/api/v1/pair` and transitions cleanly on `200` or shows actionable RFC 9457 error on `401`/`429`.
- [ ] Mutating client helpers automatically send unique `Idempotency-Key` headers.

## Test strategy
Vitest unit tests in `web/src/api/client.test.ts` and `PairPage.test.tsx` mocking `fetch` responses.
