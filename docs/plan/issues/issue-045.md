---
id: issue-045
title: Read a pairing token from the pair path
parent: null
branch: issue/issue-045
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-045: Read a pairing token from the pair path

## Intent

The phone shows "Missing pairing code" when the token is not in the `code` query parameter. The page must pair from `/pair/<token>` and still pair from `/pair?code=<token>`. `/pair/<token>` is the pair route, so a session check cannot skip it.

## Inputs

- `docs/research/pairing-code-missing.md`
- `web/src/pages/usePairDevice.ts`
- `web/src/useAppSession.ts`
- `web/src/pages/PairPage.tsx`

## Outputs

- A pair screen that posts the path token when the query is empty.
- The existing `?code=` post still works.

## Sub-tasks

1. Add a web test that loads `/pair/<token>` with an empty query and expects one post of that token, and no missing-code alert.
2. Teach the pair route and the token reader to use one `[A-Za-z0-9_-]+` path segment, then the `code` query.

## Acceptance criteria

- [ ] `/pair/<token>` with no query posts that token to `/api/v1/pair` and does not show "Missing pairing code".
- [ ] `/pair?code=<token>` still posts that token.
- [ ] `/pair` with no token shows the missing-code alert and does not call fetch.
- [ ] The first screen for `/pair/<token>` is the pair screen, not "Checking session…".

## Test strategy

Add a new test under `web/src`. Do not edit existing test files. Run the web test runner for the pair page. No live daemon.
