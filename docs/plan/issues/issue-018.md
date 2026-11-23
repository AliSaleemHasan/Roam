---
id: issue-018
title: Add Skill execution and UI Block emission tools to MCP server
parent: issue-017
branch: issue/issue-017
deps: [issue-017]
source_tasks: [task-008]
domain: api
---

# issue-018: Add Skill execution and UI Block emission tools to MCP server

## Intent
Extend the built-in MCP/Tool registry with `skill.*` tools (list/read local skills) and `ui.*` tools (`show_code_blob`, `show_diff_hunk`, `show_markdown`) so any model can dynamically render rich focused blocks on the phone screen.

## Inputs
- `issue-017` (`internal/mcp/registry.go`), `issue-014` (`internal/skill/registry.go`)

## Outputs
- `internal/mcp/skill_ui_tools.go`

## Sub-tasks
1. Register `skill.list` and `skill.read` tools backed by `SkillRegistry` so models can discover and load local skills on demand.
2. Register `ui.show_code_blob`, `ui.show_diff_hunk`, and `ui.show_markdown` tools that emit typed `UIBlockEvent` payloads onto the session's event sink.
3. Enforce size caps on emitted UI block payloads (matching the 256 KB event limit).

## Acceptance criteria
- [ ] `skill.list` and `skill.read` return discovered skills without escaping skill roots.
- [ ] Calling `ui.show_code_blob` or `ui.show_diff_hunk` emits a validated `event.block` payload to the session sink.
- [ ] Oversize UI block payloads truncate safely with `truncated: true`.

## Test strategy
Unit tests in `internal/mcp/skill_ui_tools_test.go` verifying emitted block payloads, truncation behavior, and skill discovery reads.
