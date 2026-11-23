---
id: issue-006
title: Parse and validate local agents.yaml and providers.yaml schemas
parent: null
branch: issue/issue-006
deps: [issue-002]
source_tasks: [task-003]
domain: infra
---

# issue-006: Parse and validate local agents.yaml and providers.yaml schemas

## Intent
Define typed Go config structs and strict local YAML loading/validation for `~/.roam/config.yaml`, `agents.yaml` (ACP and CLI/PTY templates), and `providers.yaml` (OpenAI-compat endpoints and audio capability flags).

## Inputs
- `docs/plan/plan.md` §3, §4, §10
- `issue-002` (`internal/logging`)

## Outputs
- `internal/config/types.go`, `internal/config/loader.go`

## Sub-tasks
1. Define YAML schemas for `Config` (`workspace_roots`, `defaults`), `AgentSpec` (`id`, `protocol: acp|pty`, `command`, `args`, `env_allowlist`, `prompt_regex`), and `ProviderSpec` (`id`, `base_url`, `api_key_env`, `keychain_key`, `models[]`, `supports_audio`).
2. Implement strict YAML loader (`KnownFields(true)`) with clear validation errors on missing required fields, duplicate IDs, or unsupported protocols.
3. Support default `~/.roam/` directory bootstrap when config files do not yet exist.

## Acceptance criteria
- [ ] Valid `config.yaml`, `agents.yaml`, and `providers.yaml` load into typed structs.
- [ ] Unknown YAML fields, duplicate agent/provider IDs, or invalid protocols return descriptive validation errors.
- [ ] Missing config directory returns empty defaults without crashing.

## Test strategy
Table-driven unit tests in `internal/config/loader_test.go` using `t.TempDir()` fixtures for valid, missing, and malformed YAML files.
