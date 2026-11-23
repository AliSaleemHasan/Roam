---
id: issue-022
title: Add bounded 25-turn tool-calling loop over local MCP registry
parent: issue-021
branch: issue/issue-021
deps: [issue-021]
source_tasks: [task-010]
domain: api
---

# issue-022: Add bounded 25-turn tool-calling loop over local MCP registry

## Intent
Enable any OpenAI-compatible model (Ollama, OpenRouter, Gemini, etc.) to act as a Tier-1 structured agent by wiring a bounded Go tool-calling loop directly to the local MCP `ToolRegistry`.

## Inputs
- `issue-021` (`internal/agent/openai_client.go`), `issue-018` (`internal/mcp/`)

## Outputs
- `internal/agent/openai_loop.go`

## Sub-tasks
1. Attach `ToolRegistry.ListSchemas()` to chat requests, parse streamed `tool_calls`, execute each tool with a 5-minute timeout, and append tool results back to conversation history.
2. Enforce a hard circuit breaker of max 25 tool turns per user input and max 3 consecutive malformed tool-call JSON payloads (`PROTOCOL_ERROR`).
3. Maintain serializable conversation history so checkpoints can resume or hand off cleanly.

## Acceptance criteria
- [ ] Multi-step tool calls execute local MCP tools and return final assistant responses over `httptest`.
- [ ] Exceeding 25 tool turns stops cleanly with a clear limit status rather than looping infinitely.
- [ ] 3 consecutive invalid tool-call JSON payloads halt with `PROTOCOL_ERROR`.

## Test strategy
Unit tests in `internal/agent/openai_loop_test.go` covering multi-turn tool execution, 25-turn circuit breaker, and malformed tool JSON handling.
