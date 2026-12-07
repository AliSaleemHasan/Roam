---
id: issue-090
title: Align web color tokens with the site
parent: null
branch: issue/issue-090
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-090: Align web color tokens with the site

## Intent

`web/src/theme/tokens.css` still paints the phone app with a slate canvas, a sky accent, and emerald and red washes. Point those roles at the site palette so later screens inherit ground, ink, quiet, and a hairline rule without a second theme.

## Inputs

- `site/src/theme/tokens.css` roles: ground `#ffffff` / `#000000`, ink `#1a1a1a` / `#f2f2f2`, quiet `#4d4d4d` / `#b5b5b5`, rule `#767676` / `#8a8a8a`, command chip `#1c1c1c` / `#141414`.
- `web/src/theme/tokens.css` and the Tailwind `@theme` aliases the screens already use (`bg-canvas`, `text-fg`, `bg-accent`, `border-border`, danger and success).

## Outputs

- `web/src/theme/tokens.css` maps those aliases onto the site roles. Accent is ink. Accent text is ground. Danger and success keep their class names and resolve to ink on the page ground with the rule as the border, not a colored wash.
- `:root` sets `color-scheme: light dark`. Tokens use `light-dark()` and a `prefers-color-scheme` fallback, matching the site.
- A Vitest file that reads the token source.

## Sub-tasks

1. Replace the slate, sky, emerald, and red-wash values with the site roles, and keep the existing Tailwind alias names so screens compile before they are restyled.
2. Add the light, dark, and `color-scheme` wiring from `site/src/theme/tokens.css`.
3. Add a source test that the site hex values are present and `#0284c7`, `#38bdf8`, `#0f172a`, `#f8fafc`, `#047857`, and `#b91c1c` are absent.

## Acceptance criteria

- [ ] `web/src/theme/tokens.css` contains `#ffffff`, `#000000`, `#1a1a1a`, and `#f2f2f2`, and does not contain the six hex values named above. Evidence: the new Vitest source assertion.
- [ ] Light and dark both come from `color-scheme` plus `light-dark()` with a `prefers-color-scheme` fallback. Evidence: the token file.
- [ ] Existing `web` Vitest for pair, projects, and sessions still passes, because those screens only consume the aliases. Evidence: `npm test` in `web/`.
- [ ] No screen markup, copy, or API client changes in this issue.

## Test strategy

Run `npm test` in `web/`. The new test reads `web/src/theme/tokens.css` as text. Proof for the slice later includes `.agents/skills/verify-roam/scripts/control-roam.sh web --evidence "$ROAM_VERIFY_EVIDENCE/site-style/web-test.txt" -- test`.
