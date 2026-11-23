---
id: issue-037
title: Add security overview and custom agents/providers YAML docs to site/
parent: issue-036
branch: issue/issue-036
deps: [issue-036]
source_tasks: [task-016]
domain: ui
---

# issue-037: Add security overview and custom agents/providers YAML docs to site/

## Intent
Document Roam's zero-trust Tailscale security architecture and copy-paste YAML examples for plugging in new agents (`claude`, `codex`, `agy`, `t3code`, `grok`) and LLM providers (`ollama`, `openrouter`, `litellm`) on the public site.

## Inputs
- `issue-036` (`site/`), `docs/plan/plan.md` §4, §10

## Outputs
- `site/src/pages/SecurityDocs.tsx`, `site/src/pages/ProvidersDocs.tsx`

## Sub-tasks
1. Add a Security page detailing the 3-layer zero-trust boundary (`tsnet` Funnel off, `WhoIs` owner lock, 5-min 1-time QR + `HttpOnly` cookie, local-only YAML, OS keychain secrets) and explicit out-of-scope threats.
2. Add a Custom Providers & Agents docs page with validated YAML examples for ACP, CLI/PTY (`t3code`/`agy`), OpenAI-compat (`ollama`/`openrouter`/`litellm`), and local skills.
3. Wire client/static navigation between Landing, Security, and Providers pages.

## Acceptance criteria
- [ ] YAML examples in docs match the exact schema validated by `internal/config/` (`issue-006`).
- [ ] Security page contains zero real tokens, secrets, or internal hostnames (placeholders only).
- [ ] Static build outputs clean routes with working navigation links.

## Test strategy
Build check (`npm run build` in `site/`) plus automated schema validation test parsing code-block YAML examples against `internal/config` schema.
