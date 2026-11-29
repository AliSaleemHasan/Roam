# Code elevation — site Start init row

- Date: 2026-11-29
- Mode: auto-apply
- Scope: the new Start list item in `site/index.html` (the `roam init` command row and the `config.yaml` example, lines 69–80)

## Summary
Reviewed that list item against all 13 dimensions. The rest of the page was not in scope. Single responsibility holds: one row shows one command, one static file example, and one containment sentence. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, subtype, or interface. Dependency inversion does not apply: the row is static markup and reuses the existing `button[data-copy]` copy control. The command text is repeated in the heading, the sample, and `data-copy`, which is the same shape as the `roam up` row, not a duplicated policy. The button's accessible name is `Copy roam init command`, `data-copy` is `roam init`, and the example key is `workspace_roots` with the placeholder path `/home/you/code`. There is no branch, catch, fetch, secret, or user-controlled HTML. The four Start rows are a fixed list, so the frontend fetch and unbounded-list rules do not apply. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. A missing button name or a `fetch(` call would be MUST-FIX. This row has `type="button"`, `aria-label="Copy roam init command"`, visible text `Copy`, and `data-copy="roam init"`. `site/index.html` does not call `fetch(`. Wording and layout preferences were not treated as findings.

## Tests
No production file was edited, so `node --test site/tests/*.test.mjs` was not run.

## Follow-ups
None. The download row and the rest of `site/index.html` were outside this pass.
