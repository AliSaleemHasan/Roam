# Code elevation — phone shell

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/App.tsx`. Interfaces only: `useAppSession` (`session`, `section`, `selectSection`, `completePairing`) and `HomePage` props (`section`, `device`, `pairedAt`). `web/src/App.shell.test.tsx` was not edited.

## Summary
Reviewed the shell entry against all 13 dimensions. The file branches on the three session kinds and, once paired, renders one primary nav plus one main. It does not fetch, persist, or authorize. Open-closed does not bite: destinations are the three-row `NAV_ITEMS` table, and section-to-path policy stays in `useAppSession`. Liskov and interface segregation do not apply: there is no subtype, and both `UseAppSessionResult` and `HomePageProps` are used in full. Dependency inversion holds: this file does not import the HTTP client, and the shell test fakes `fetch` above it. Cyclomatic complexity is two kind guards and a current-item ternary. After `pair` and `checking`, the session type is `paired`, so `device` and `pairedAt` are real fields. Nothing here catches, swallows, or rethrows. Markup stays in the shell, session load stays in the hook, and section bodies stay in `HomePage`. No injection, secret, user-supplied URL, write path, or unsanitized HTML. The skip target is the static `#main-content`. Nav ids are the `ShellSection` constants, and the controls are `type="button"`. There is no `Date.now()` and no `new Client()` in this file. There is no `useEffect` plus `fetch`, and the nav maps three fixed destinations, not an unbounded list.

The dominant risk is a drive-by extract that would drop a class token the frozen shell test locks. That was not done. `font-[650]` and `tracking-[-0.02em]` stay on the wordmark and the current item. The wordmark `hidden md:inline-flex` stays: the wide top bar shows it, and the narrow bottom bar keeps the three destinations. The checking branch has no skip link and no main because that screen has no repeated block to skip. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] Single Responsibility — primary nav stays in the shell entry
- File: `web/src/App.tsx:58`
- Smell: The paired return inlines the fixed bar, the wordmark, and the three destinations next to the pair and checking gates.
- Change: Not applied. A one-caller nav component would not remove a side effect or a duplicated policy. The shell entry owns the bar.
- Status: deferred

## Tests
`web/src/App.tsx` was not edited, so the full web suite was not re-run.

`cd web && npx vitest run src/App.shell.test.tsx`

```
✓ src/App.shell.test.tsx (1 test) 178ms

Test Files  1 passed (1)
     Tests  1 passed (1)
```

`web/src/App.shell.test.tsx` was not modified.

## Follow-ups
None. Do not move the locked utilities into a stylesheet, and do not turn the wordmark into a narrow-screen item. Both would fail the frozen shell test without changing a policy.
