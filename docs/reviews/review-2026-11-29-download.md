# Code elevation — site Start download row

- Date: 2026-11-29
- Mode: auto-apply
- Scope: the Start download row in `site/index.html` after `f002436` (commit `5000518`, lines 55–69). The rest of the page was not in scope.

## Summary
Reviewed the replacement of `curl -fsSL .../install.sh | sh` with a static link to `https://github.com/roam-dev/roam/releases/latest` and one sentence naming the Windows zip (`roam.exe`) and the macOS and Linux tar.gz. Single responsibility holds: the row shows one release URL, the archive for each system, and the existing copy control. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, subtype, or interface. Dependency inversion does not apply: the row is static markup and reuses `button[data-copy]`. The URL is repeated in the link, the visible text, and `data-copy`, which matches the other Start rows and is not a duplicated policy. The button stays `type="button"`, `aria-label="Copy latest release URL"`, visible text `Copy`, and `data-copy` equal to that same https URL. The link is a fixed https address with no `target`, so it is not an unsanitized template, a user-supplied URL, or a new tab with `window.opener`. There is no branch, catch, secret, `curl`, `| sh`, `install.sh`, or `fetch(`. `roam init` and `roam up` are unchanged. The four Start rows stay a fixed list, so the frontend fetch and unbounded-list rules do not apply. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. A leftover curl pipe or a `fetch(` call would be MUST-FIX. The row links to `https://github.com/roam-dev/roam/releases/latest` and says Windows uses a zip and the program is `roam.exe`, and macOS and Linux use a tar.gz. Wording preferences were not treated as findings. `site/index.html` was not edited.

## Tests
`node --test site/tests/*.test.mjs`

```
ℹ tests 14
ℹ pass 14
ℹ fail 0
```

`site/tests/start-download.test.mjs` was not modified. The built Start section check passed: latest release URL, Windows zip and `roam.exe`, macOS and Linux tar.gz, and no `curl`, `| sh`, or `install.sh`.

## Follow-ups
None. The `roam init` row, the disclosures, and the rest of `site/index.html` were outside this pass.
