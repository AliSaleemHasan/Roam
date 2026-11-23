---
id: issue-031
title: Build dynamic rich block renderer and virtualized session stream
parent: null
branch: issue/issue-031
deps: [issue-030]
source_tasks: [task-014]
domain: ui
---

# issue-031: Build dynamic rich block renderer and virtualized session stream

## Intent
Render whatever output the active model emits cleanly on mobile—markdown answers, focused code blobs, on-demand diff hunks, and terminal output—inside a virtualized list that stays smooth on long sessions.

## Inputs
- `issue-030` (`web/src/store/useRoamStore.ts`)

## Outputs
- `web/src/components/RichBlockCard.tsx`, `web/src/components/SessionStream.tsx`

## Sub-tasks
1. Implement `RichBlockCard` switching exhaustively on discriminated union `block_kind` (`markdown`, `code_blob`, `diff_hunk`, `terminal`) with mobile horizontal scroll, copy button, and truncation indicator.
2. Implement virtualized `SessionStream` (`@tanstack/react-virtual`) with sticky auto-scroll that yields cleanly when the user scrolls up.
3. Add on-demand diff drawer querying `GET /api/v1/projects/:id/diff?stat=1` and lazily loading individual file hunks on tap.

## Acceptance criteria
- [ ] All four block kinds (`markdown`, `code_blob`, `diff_hunk`, `terminal`) render cleanly at 390px width without page overflow.
- [ ] Rendering 1,000+ streamed events mounts only visible viewport items via virtualization.
- [ ] Tapping a changed file lazily fetches only that file's diff hunk.

## Test strategy
Vitest + Testing Library unit tests in `web/src/components/RichBlockCard.test.tsx` covering every block variant and empty/truncated states.
