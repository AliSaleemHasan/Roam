# Code elevation — site copy for the live MVP

- Date: 2026-12-07
- Mode: auto-apply
- Scope: the copy change in commit `d6ab9c8` (`site/index.html` disclosure "What the phone shows", line 113; `site/providers/index.html` `supports_audio` definition, lines 196–197). Hero, start steps, CSS, and YAML samples were not in scope.

## Summary
Reviewed those two sentences against all 13 dimensions. Single responsibility holds: the disclosure still only says what the phone shows, and the definition-list entry still only defines `supports_audio`. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, subtype, or interface. Dependency inversion does not apply: both pages are static markup. The new facts are not a second copy of an authorization or persistence rule; the existing checkpoint, handoff, voice, and MCP sentences stay because issue-095 requires them. Names match the shipped phone: a CLI session shows the terminal, the phone can scan again or connect Ollama, LM Studio, or another OpenAI-compatible address, and `supports_audio` accepts an audio turn. The removed claims ("not a narrow terminal", "transcribe") are gone, and the word forge was not added. There is no branch, catch, secret, user-controlled HTML, or request from this page. The sentences do not embed a URL the browser fetches. `site/src/main.ts` is unchanged and still only mounts copy buttons and the hero scene. The pages are not a data query and not an unbounded list, so the frontend fetch rules and the backend data-access rules do not apply. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. Putting back "not a narrow terminal" or "transcribe", or adding the word forge, would fail the locked copy tests and was not done. Wording preferences were not treated as findings. `site/index.html` and `site/providers/index.html` were not edited.

## Tests
`node --test site/tests/live-mvp-copy.test.mjs site/tests/no-forge-copy.test.mjs`

```
✔ overview describes a CLI terminal and a local-model scan or connect
✔ providers describes supports_audio as an audio turn
✔ site/index.html contains no custom forge integration claims
✔ site/index.html highlights voice-first local agent control with MCP
ℹ tests 4
ℹ pass 4
ℹ fail 0
```

No test file was modified. The lead already saw the full site suite pass (22 tests); that suite was not re-run here.

## Follow-ups
None. The phone app in `web/` is a separate issue and was not reviewed.
