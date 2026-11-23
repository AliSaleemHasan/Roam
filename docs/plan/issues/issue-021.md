---
id: issue-021
title: Implement OpenAI-compat SSE client, 429 classifier, and audio input
parent: null
branch: issue/issue-021
deps: [issue-007, issue-018]
source_tasks: [task-010]
domain: api
---

# issue-021: Implement OpenAI-compat SSE client, 429 classifier, and audio input

## Intent
Implement the standard OpenAI-compatible `/v1/chat/completions` streaming HTTP client covering Ollama, LM Studio, OpenRouter, LiteLLM, Gemini, and OpenAI, with retry/timeout rules, error classification, and native audio input pass-through.

## Inputs
- `issue-007` (`internal/config/`), `issue-018` (`internal/mcp/`), `issue-019` (`internal/agent/provider.go`)

## Outputs
- `internal/agent/openai_client.go`, `internal/agent/openai_audio.go`

## Sub-tasks
1. Implement SSE streaming client with 15s connect/header timeout, 90s idle stream timeout, and max 2 jittered retries on transient `5xx`/network errors (zero retries on `401`/`403`/quota).
2. Classify upstream HTTP errors and finish reasons (`length`, `429`, `insufficient_quota`) into normalized `TOKEN_LIMIT`, `RATE_LIMITED_429`, `AUTH_ERROR`, and `NETWORK_ERROR`.
3. Encode uploaded audio clips (`input_audio`) directly into chat messages when the selected model declares `supports_audio: true`.

## Acceptance criteria
- [ ] SSE chunks stream incrementally into `AgentEvent` callbacks against an `httptest` server.
- [ ] `429`/quota/`length` responses classify accurately without blind retry loops on auth or quota exhaustion.
- [ ] Audio input attaches cleanly as `input_audio` for audio-capable models and returns a clear error for text-only models.

## Test strategy
Unit tests in `internal/agent/openai_client_test.go` using `httptest.Server` simulating SSE streams, `429`, `503` retry, and audio payloads.
