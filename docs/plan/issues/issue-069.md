---
id: issue-069
title: Add one-tap Scan again and guided Connect model server UI
parent: null
branch: issue/issue-069
deps: []
source_tasks: [task-004]
domain: ui
---

# issue-069: Add one-tap Scan again and guided Connect model server UI

## Intent

When no agents or local models are detected yet, the phone UI shows disabled dropdowns and `"No agents configured."` with no way for a non-technical user to recover. Adding a friendly "Scan again" action and preset buttons for Ollama, LM Studio, and Custom OpenAI-compatible URLs lets non-technical users connect their exact model lists from the browser without editing YAML.

## Inputs

- `web/src/api/client.ts` (`getCapabilities`, `apiPost`)
- `web/src/pages/useWorkspaceData.ts`
- `web/src/pages/NewSessionForm.tsx`
- `web/src/pages/SessionsPanel.tsx`
- `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` from `issue-068`

## Outputs

- `rescanCapabilities()` and `connectProvider(req)` typed client helpers in `web/src/api/client.ts`, wired into `useWorkspaceData.ts` so capabilities update in place without a full page reload.
- `NewSessionForm.tsx` renders each agent's and provider's exact model IDs verbatim in the Model `<select>` (no synthetic `"default"` option).
- A guided `ConnectProviderCard` component rendered in `SessionsPanel.tsx` automatically when no agents/providers exist (and toggleable via a compact "Connect / Scan" button when some already exist), offering:
  1. One-tap **"Scan again"** button.
  2. Quick presets (**Ollama**, **LM Studio**, **Custom URL**) that pre-fill `id` and `base_url` with plain-English instructions and an inline RFC 9457 error alert if unreachable.

## Sub-tasks

1. Add `rescanCapabilities` and `connectProvider` in `web/src/api/client.ts` and expose `rescan` / `connectProvider` actions in `web/src/pages/useWorkspaceData.ts`.
2. Build `web/src/components/ConnectProviderCard.tsx` with accessible labels, loading/disabled states, "Scan again", and Ollama/LM Studio/Custom presets, and integrate it into `SessionsPanel.tsx`.
3. Add Vitest tests in `web/src/components/ConnectProviderCard.test.tsx` and update `web/src/pages/NewSessionForm.test.tsx` and `web/src/api/workspaceClient.test.ts`.

## Acceptance criteria

- [ ] When capabilities have no agents or providers, the Sessions view shows a guided setup card with a "Scan again" button and Ollama / LM Studio / Custom URL presets.
- [ ] Clicking "Scan again" calls `POST /api/v1/capabilities/rescan` and immediately enables the Agent and Model selects with the exact discovered models.
- [ ] Submitting a preset or custom URL calls `POST /api/v1/providers`, shows plain-English errors on failure, and populates the selects with the exact models on success.
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.

## Test strategy

Add `web/src/components/ConnectProviderCard.test.tsx` and update `web/src/pages/NewSessionForm.test.tsx` and `web/src/api/workspaceClient.test.ts`. Run `npm --prefix web test` and `npm --prefix web run build`.
