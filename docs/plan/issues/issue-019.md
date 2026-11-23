---
id: issue-019
title: Define AgentProvider interface and implement ACP JSON-RPC adapter
parent: null
branch: issue/issue-019
deps: [issue-007, issue-018]
source_tasks: [task-009]
domain: api
---

# issue-019: Define AgentProvider interface and implement ACP JSON-RPC adapter

## Intent
Define the unified `AgentProvider` interface and build the Tier-1 ACP adapter (`github.com/coder/acp-go-sdk`) supporting stdio JSON-RPC 2.0, local MCP server injection, native session ID capture/resume, and structured permission callbacks.

## Inputs
- `issue-007` (`internal/config/`), `issue-018` (`internal/mcp/`)

## Outputs
- `internal/agent/provider.go`, `internal/agent/acp.go`

## Sub-tasks
1. Define `AgentProvider` (`StartSession`, `SendInput`, `Resume`, `RespondPermission`, `Stop`) and normalized event/error types (`Chunk`, `Block`, `PermissionRequest`, `Status`, `ErrorKind`).
2. Implement `ACPAdapter` spawning ACP subprocesses with `mcpServers` pointing to the local MCP server, capturing `native_session_id`, and forwarding permission callbacks cleanly.
3. Cap malformed JSON-RPC parse errors at 3 consecutive frames before emitting `PROTOCOL_ERROR`.

## Acceptance criteria
- [ ] `ACPAdapter` completes handshake, streams output chunks, and relays native permission callbacks against a mock stdio JSON-RPC subprocess.
- [ ] Native `session_id` is captured and passed to `Resume`.
- [ ] 3 consecutive malformed JSON frames terminate the turn with `PROTOCOL_ERROR`.

## Test strategy
Unit tests in `internal/agent/acp_test.go` using an in-process Go helper subprocess speaking JSON-RPC over stdio.
