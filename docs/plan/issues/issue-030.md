---
id: issue-030
title: Implement WS last_event_id client and multi-project session switcher
parent: issue-029
branch: issue/issue-029
deps: [issue-029]
source_tasks: [task-013]
domain: ui
---

# issue-030: Implement WS last_event_id client and multi-project session switcher

## Intent
Build the resilient WebSocket client with automatic exponential reconnect using `after=<last_event_id>`, optimistic state store, and compact mobile project/session switcher threads.

## Inputs
- `issue-029` (`web/src/api/client.ts`)

## Outputs
- `web/src/realtime/wsClient.ts`, `web/src/store/useRoamStore.ts`, `web/src/components/ProjectSwitcher.tsx`, `web/src/components/SessionList.tsx`

## Sub-tasks
1. Implement `RoamWSClient` tracking `last_event_id` per session, reconnecting with backoff on mobile network drops, handling `resync.required`, and deduplicating incoming event IDs.
2. Build client state store caching capabilities, projects, and active sessions with optimistic prompt append and live status pills (`running`, `waiting_permission`, `paused_resumable`, `completed`, `failed`).
3. Build mobile-first `ProjectSwitcher` (including create-new-project modal) and parallel `SessionList` thread cards with new-session drawer (pick project, agent, model, worktree toggle).

## Acceptance criteria
- [ ] Simulated WS disconnect reconnects with `?after=<last_event_id>` and applies missed events with zero duplicate frames.
- [ ] Users can switch between multiple projects and concurrent sessions cleanly on a 390px mobile viewport.
- [ ] Sending a prompt shows immediately via optimistic state and reconciles with server `accepted_event_id`.

## Test strategy
Vitest tests in `web/src/realtime/wsClient.test.ts` and `SessionList.test.tsx` verifying reconnect cursors, `resync.required`, and deduplication.
