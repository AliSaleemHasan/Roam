---
id: issue-017
title: Build local MCP tool registry and VCS/Forge tool handlers
parent: null
branch: issue/issue-017
deps: [issue-010, issue-012, issue-014]
source_tasks: [task-008]
domain: api
---

# issue-017: Build local MCP tool registry and VCS/Forge tool handlers

## Intent
Create the built-in local MCP/Tool server and registry that exposes composable `vcs.*` and `forge.*` tools to any connected ACP or OpenAI-compat model with structured JSON schemas and execution timeouts.

## Inputs
- `issue-010` (`internal/vcs/`), `issue-012` (`internal/forge/`), `issue-014` (`internal/skill/`)

## Outputs
- `internal/mcp/registry.go`, `internal/mcp/server.go`, `internal/mcp/vcs_forge_tools.go`

## Sub-tasks
1. Define a typed `ToolRegistry` (`Register`, `ListSchemas`, `Invoke(ctx, name, argsJSON)`) enforcing per-tool execution timeouts and structured JSON errors.
2. Register `vcs.*` tools (`status`, `diff_stat`, `diff_file`, `read_blob`, `commit`, `push`, `revert`) and `forge.*` tools (`list_prs`, `get_pr`, `get_pr_diff`, `comment_pr`, `list_checks`, `merge_pr`) scoped to the active session's worktree.
3. Expose the registry over a local MCP JSON-RPC endpoint/transport (`stdio` or loopback Unix socket) consumable by ACP agents.

## Acceptance criteria
- [ ] `ListSchemas` returns valid JSON Schema tool definitions consumable by both MCP and OpenAI `tools` payloads.
- [ ] Invoking `vcs.diff_stat` or `forge.list_prs` executes against the session's scoped repo and returns structured JSON.
- [ ] Unknown tools or invalid argument payloads return clean structured errors without panicking.

## Test strategy
Unit tests in `internal/mcp/` invoking registered `vcs.*` and `forge.*` tools against temporary Git repos and mock Forge drivers.
