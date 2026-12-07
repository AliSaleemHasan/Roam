---
id: issue-095
title: Update site copy for the live MVP
parent: null
branch: issue/issue-095
deps: []
source_tasks: [task-005]
domain: ui
---

# issue-095: Update site copy for the live MVP

## Intent

The site look is already right. Two claims are not. The overview says the phone is structured blocks and not a terminal, and Providers says `supports_audio` means the model can transcribe voice. The live app shows ACP text, tool prompts, and diffs, opens a CLI session as a terminal, takes voice on this connection, and can scan or connect a local model.

## Inputs

- `site/index.html` disclosure "What the phone shows".
- `site/providers/index.html` description of `supports_audio`.
- `site/tests/site.test.mjs` and `site/tests/no-forge-copy.test.mjs`.
- Shipped behavior: three protocols (`acp`, `pty`, `openai`), browser dictation or forwarded audio, `POST /api/v1/capabilities/rescan` and `POST /api/v1/providers` from the phone.

## Outputs

- Overview copy that keeps checkpoint, cross-model handoff, voice, MCP, the diff card, the single binary, tsnet, download, `roam up`, the QR, and Tailscale.
- A sentence that a CLI session shows the terminal, and a sentence that the phone can scan again or connect Ollama, LM Studio, or another OpenAI-compatible address.
- Removal of the claim that the phone is not a terminal.
- `supports_audio` described as whether the model accepts an audio turn, not as transcription.
- Site tests locked to those words. No CSS, token, or hero change.

## Sub-tasks

1. Rewrite the two overview sentences and the `supports_audio` definition. Leave the hero, the start steps, and the YAML samples.
2. Extend `site/tests/site.test.mjs` for the terminal sentence, the local-model sentence, and the absence of "not a terminal".
3. Assert the providers page does not say transcribe. Keep the no-forge and air-gap tests green.

## Acceptance criteria

- [ ] Built overview text matches terminal for a CLI session, and scan or connect for a local model, and does not say the view is not a terminal. Evidence: `site/tests/site.test.mjs`.
- [ ] Existing differentiator assertions still pass: single binary, tsnet, cross-model, checkpoint, agent, LLM, voice, MCP, mobile, diff card, download, `roam up`, QR, Tailscale. Evidence: the same test.
- [ ] `supports_audio` does not say transcribe, and the page does not say forge. Evidence: providers markup test and `no-forge-copy.test.mjs`.
- [ ] `npm test` in `site/` passes, and the built site still has no runtime network call. Evidence: the air-gap test.

## Test strategy

Run `npm test` in `site/`. Proof command: `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/site-style/site-test.txt" -- test`. The phone app is a separate issue. Do not edit `web/`.
