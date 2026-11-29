# Code elevation — session dropdowns

- Date: 2026-11-29
- Mode: auto-apply
- Scope: production diff `7bcdc25061bdf9cd31ad41368564204190c76aa9..HEAD` on `issue/issue-064` — `web/src/pages/NewSessionForm.tsx`, `web/src/types/workspace.ts`, `web/src/api/client.ts`, `site/providers/index.html`

## Summary
Reviewed the session form's native Agent and Model selects, the `models` field on `CapabilityAgent`, and the providers-page field note. Liskov and interface segregation do not apply: there is no subtype and no new interface that forces a dummy method. Open-closed does not apply: agents and provider-only ids fold into one option list, not a switch over agent kinds. Dependency inversion holds: `NewSessionForm` takes `capabilities` and `onStartSession` and does not construct a client. Single responsibility holds: `buildAgentOptions` only builds the catalog, and the component owns selection and submit. The catalog is every agent, then every provider whose id is not already an agent. Model options are that entry's `models` only. A missing or null `models` array parses as `[]`. Empty agents and an agent with no models disable the selects, show one sentence, and do not submit. Capabilities still null disables submit and shows no sentence. React escapes option text. The submitted model has to be one of the selected entry's options. No query library, no custom combobox, and no new fetch. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 3 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — optional models and a one-line normalizer
- File: `web/src/types/workspace.ts:6`, `web/src/api/client.ts:343`, `web/src/pages/NewSessionForm.tsx:24`
- Smell: `parseCapabilityAgent` always sets `models` through `readOptionalStringArray`, which turns a missing or null field into `[]`. The type still says `models?`. `agentModels` exists only to turn `undefined` into `[]`. The frozen form test builds one agent without the field, which is why the property stayed optional.
- Change: Not applied. Making `models` a required `readonly string[]` fails `tsc` on that fixture. Tests were not edited.
- Status: deferred

### [NICE-TO-HAVE] Naming — the agent select's description is the notice sentence
- File: `web/src/pages/NewSessionForm.tsx:230`
- Smell: The agent `select` sets `aria-describedby` only when `notice === "No agents configured."`. The model `select` uses `notice !== null`. The association is the display copy, so a wording change drops the description without a type error. The paragraph is still in the document.
- Change: Not applied. A reason code would not change behavior, and the locked copy is the sentence the issue asks for.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — the project error is not on the button path
- File: `web/src/pages/NewSessionForm.tsx:144`
- Smell: Missing capabilities, agent, or model returns before any message. A missing project then sets "Select a project, agent, and model." The submit button is already disabled for every one of those cases, including `submitting`. The handler does not read `submitting`, so a second submit before the next render is not rejected inside the function. Neither path swallows an API error. The `catch` still records `formatSubmitError`.
- Change: Not applied. The locked tests click the disabled button once and expect no session. Unifying the guards would not change that result.
- Status: deferred

## Tests
`cd web && npx tsc --noEmit && npx vitest run src/pages/NewSessionForm.test.tsx src/pages/HomePageWorkspace.test.tsx`

```
✓ src/pages/NewSessionForm.test.tsx (5 tests)
✓ src/pages/HomePageWorkspace.test.tsx (3 tests)
Test Files  2 passed (2)
     Tests  8 passed (8)
```

`tsc --noEmit` exited 0. No production file was edited. `web/src/pages/NewSessionForm.test.tsx` and `web/src/pages/HomePageWorkspace.test.tsx` were not modified.

## Follow-ups
None. Same-id model fallback stays on the server in `resolvedAgentModels`. The form reads `agents[].models` as already resolved and does not union other providers.
