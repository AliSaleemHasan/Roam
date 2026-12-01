---
id: issue-073
title: Remove stale forge fields and copy from web/ and site/
parent: null
branch: issue/issue-073
deps: [issue-072]
source_tasks: [task-003]
domain: ui
---

# issue-073: Remove stale forge fields and copy from web/ and site/

## Intent

`web/src/` still parses unused `forge_type` and `forge_remote` fields on projects, and `site/` still advertises "any forge" instead of Roam's voice-first, MCP-first positioning. Cleaning both keeps the frontend types and public landing site aligned with the simplified backend and updated `mvp.md`.

## Inputs

- `web/src/types/workspace.ts`
- `web/src/api/client.ts`
- `web/src/api/workspaceClient.test.ts`
- `site/index.html` and `site/tests/site.test.mjs`

## Outputs

- `forge_type` and `forge_remote` removed from `ProjectRecord`, `parseProjectRecord`, and `workspaceClient.test.ts` (including unused `forges: []` fixture keys).
- `site/index.html` copy updated to remove "any forge" and highlight voice-first local agent control with MCP.
- `site/tests/site.test.mjs` updated to match the new positioning instead of asserting `\bforge`.

## Sub-tasks

1. Remove `forge_type` and `forge_remote` from `web/src/types/workspace.ts`, `web/src/api/client.ts`, and `web/src/api/workspaceClient.test.ts`.
2. Update `site/index.html` and `site/tests/site.test.mjs` to reflect voice-first, MCP-first positioning without forge claims.
3. Run `npm --prefix web test`, `npm --prefix web run build`, and `node --test site/tests/site.test.mjs`.

## Acceptance criteria

- [ ] `web/src/` contains no `forge_type`, `forge_remote`, or `forges` references.
- [ ] `site/index.html` no longer advertises custom forge integrations and reflects voice-first, MCP-first control.
- [ ] `npm --prefix web test`, `npm --prefix web run build`, and `site` tests all pass.

## Test strategy

Run `npm --prefix web test`, `npm --prefix web run build`, and `node --test site/tests/site.test.mjs`.
