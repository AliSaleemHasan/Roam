---
id: issue-014
title: Implement local skill registry and fsnotify discovery cache
parent: issue-013
branch: issue/issue-013
deps: [issue-013]
source_tasks: [task-006]
domain: infra
---

# issue-014: Implement local skill registry and fsnotify discovery cache

## Intent
Auto-discover local agent skills (`.agents/skills`, `.claude/commands`, `~/.agents/skills`) and keep discovered capabilities cached in RAM with `fsnotify` refresh so `/api/v1/capabilities` responds instantaneously.

## Inputs
- `issue-013` (`internal/discovery/scanner.go`)

## Outputs
- `internal/skill/registry.go`, `internal/discovery/cache.go`

## Sub-tasks
1. Implement `SkillRegistry` scanning global (`~/.agents/skills`) and per-project (`.agents/skills`, `.claude/commands`) markdown files, parsing frontmatter `name` and `description`.
2. Implement an in-memory `DiscoveryCache` holding scanned agents, providers, forges, and skills with thread-safe reads and manual `Rescan()`.
3. Watch skill and config directories via `fsnotify` with 500ms debounce to refresh cached skills automatically.

## Acceptance criteria
- [ ] `SkillRegistry` discovers valid `SKILL.md` and command markdown files across global and project directories.
- [ ] Cached reads return in < 1ms without hitting disk or network.
- [ ] Adding or editing a skill file triggers a debounced cache refresh within 1s.

## Test strategy
Unit tests in `internal/skill/registry_test.go` and `internal/discovery/cache_test.go` using `t.TempDir()` skill fixtures and live file writes.
