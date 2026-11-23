---
id: issue-025
title: Implement cross-model handoff brief compiler and permission relay
parent: issue-023
branch: issue/issue-023
deps: [issue-024]
source_tasks: [task-011]
domain: api
---

# issue-025: Implement cross-model handoff brief compiler and permission relay

## Intent
Allow developers to seamlessly switch a paused session from one agent/model to another (e.g., Claude to Codex or Ollama) from the exact stop point, and wire live native permission prompt persistence and resolution.

## Inputs
- `issue-024` (`internal/session/resume.go`)

## Outputs
- `internal/session/handoff.go`, `internal/session/permissions.go`

## Sub-tasks
1. Implement `CompileHandoffBrief(checkpoint, goal, recentSteps)` producing a bounded deterministic prompt brief containing original goal, completed steps, failure reason, `git_head_sha`, changed/untracked files, and diff excerpt.
2. Implement `Handoff(ctx, sessionID, targetAgentID, targetModelID, note)` updating the session's active provider and resuming inside the exact same worktree with the compiled brief.
3. Implement `HandlePermissionRequest` / `ResolvePermission` persisting prompts to `permission_prompts`, transitioning status to `waiting_permission`, and resolving idempotently by `perm_id`.

## Acceptance criteria
- [ ] `Handoff` switches provider/model on a `paused_resumable` session and feeds the target provider the compiled brief + preserved worktree path.
- [ ] Resolving the same `perm_id` twice is idempotent and delivers the decision to the waiting agent exactly once.
- [ ] Pending permissions survive a client disconnect and remain queryable via `Store`.

## Test strategy
Unit tests in `internal/session/handoff_test.go` verifying brief truncation bounds, provider switching across two fake providers, and idempotent permission resolution.
