# Code elevation — web theme tokens

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/theme/tokens.css` and callers of the existing color aliases (`bg-canvas`, `text-fg`, `bg-accent`, `border-border`, danger, and success). Screens were not restyled. `web/src/theme/tokens.test.ts` was not edited.

## Summary
Reviewed the site-palette token file against all 13 dimensions. Single responsibility holds: the file is the palette and the document ground, not a screen. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, no subtype, and no fat interface. Dependency inversion does not apply: nothing here imports a client or a database. Cyclomatic complexity does not apply: the `prefers-color-scheme` block and the `light-dark()` block are the two scheme paths the issue requires, and they assign the same roles. Error encapsulation does not apply. Separation of concerns holds: screen markup still uses the old alias names, and this file does not embed that markup. No injection, secret, authz gap, user URL, or unsanitized HTML. The frozen source test already reads the file. There is no fetch, list, or query, so the frontend data-access rules do not apply.

The alias map matches the issue. Canvas and surface are ground. Subtle surface is stage. Border is rule. Foreground is ink. Muted text is quiet. Accent is ink, accent hover is press, and accent text is ground. Danger and success keep their names and resolve to ink on ground with the rule as the border. That collapse is the product constraint, not a defect. Callers in the app shell, pair, projects, sessions, and the voice and permission cards use those aliases. No screen hardcodes a slate, sky, emerald, or red hex.

Tailwind v4.3.5 emits the `@theme inline` self-references inside `@layer theme`. The unlayered `:root` later in the file sets the same names to `var(--ground)`, `var(--ink)`, and the other roles, and unlayered rules beat the theme layer. `bg-canvas` inlines `var(--color-bg)`. The utilities therefore follow light and dark. The self-reference is the bridge those class names need, not a cycle at computed-value time. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — command-chip hex is written three times
- File: `web/src/theme/tokens.css:28`, `web/src/theme/tokens.css:55`, `web/src/theme/tokens.css:67`
- Smell: `--surface-code` is `#1c1c1c` on `:root`, `#141414` in the dark media query, and `light-dark(#1c1c1c, #141414)` in the `@supports` block. The other roles use one `*-light` variable and one `*-dark` variable. A missed edit would desync the chip from one of the two scheme paths. This is repeated glue, not an authz or money rule.
- Change: Not applied. `site/src/theme/tokens.css` writes the chip the same way, and this issue is to follow that wiring. No caller reads `--surface-code` yet.
- Status: deferred

## Tests
`tokens.css` was not edited, so the full web suite was not re-run. The lead already recorded that suite as 27 files and 70 tests.

`cd web && npm test -- src/theme/tokens.test.ts`

```
✓ src/theme/tokens.test.ts (1 test) 3ms

Test Files  1 passed (1)
     Tests  1 passed (1)
```

`web/src/theme/tokens.test.ts` was not modified.

## Follow-ups
None for this file. `TerminalView` still passes the specified value of `--color-fg` (`var(--ink)`) into xterm, which only accepts hex or `rgb()` and otherwise keeps its default theme. That read predates the site palette. Fixing it belongs in the caller, and flattening these aliases to hex would drop the required `light-dark()` wiring.
