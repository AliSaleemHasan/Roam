# Code elevation — site Start home-directory sentence

- Date: 2026-11-29
- Mode: auto-apply
- Scope: the Start section change in `site/index.html` after `4853720` (commit `ac024aa`: the `roam init` row, line 73). The rest of the page was not in scope.

## Summary
Reviewed the replacement of the `workspace_roots` example (`/home/you/code`) with one static sentence. Single responsibility holds: the row still shows one command, the question `roam init` asks, and the existing containment sentence. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, subtype, or interface. Dependency inversion does not apply: the row is static markup and reuses the existing `button[data-copy]` control. Repeating `roam init` in the heading, the sample, the sentence, and `data-copy` matches the `roam up` row; it is not a duplicated policy. The button stays `type="button"`, `aria-label="Copy roam init command"`, visible text `Copy`, and `data-copy="roam init"`. The `roam up` row is unchanged. There is no branch, catch, secret, user-controlled HTML, or path from this machine. `site/index.html` does not contain `/home/you` and does not call `fetch(`. `site/src/main.ts` only mounts copy buttons and the hero scene. The four Start rows stay a fixed list, so the frontend fetch and unbounded-list rules do not apply. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. A leftover `/home/you` path or a `fetch(` call would be MUST-FIX. The new sentence is: `roam init` asks for the folder that should hold projects. The suggestion is inside the home directory on macOS, Windows, and Linux. Wording and layout preferences were not treated as findings. `site/index.html` was not edited.

## Tests
`node --test site/tests/*.test.mjs`

```
ℹ tests 13
ℹ pass 13
ℹ fail 0
```

`site/tests/start-init.test.mjs` was not modified. The built Start section check and the source `fetch(` check both passed.

## Follow-ups
None. The download row, the disclosures, and the rest of `site/index.html` were outside this pass.
