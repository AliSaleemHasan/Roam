---
id: issue-091
title: Restyle the app shell to the site chrome
parent: null
branch: issue/issue-091
deps: [issue-090]
source_tasks: [task-002]
domain: ui
---

# issue-091: Restyle the app shell to the site chrome

## Intent

The phone shell is a left sidebar on wide windows, a filled pill for the current item, and an uppercase accent wordmark. Make it the site chrome: one nav, a top bar when wide, a bottom bar when narrow, and the current page marked by an underline and weight.

## Inputs

- `web/src/App.tsx` and `useAppSession` section state (`sessions`, `projects`, `device`).
- Site chrome in `site/src/styles/landing.css`: wordmark weight about 650, tracking `-0.02em`, quiet links, 2px underline, ink focus ring, press scale `0.97` only when motion is allowed.

## Outputs

- `web/src/App.tsx` nav. Wide: top bar, not `md:flex-col` sidebar. Narrow: the same items fixed to the bottom with `safe-area-inset-bottom`. Wordmark text is `Roam` in sentence case.
- Current item: `aria-current="page"`, ink color, weight, and a 2px underline. Other items are quiet. No filled pill and no accent color.
- Skip link and focus use a 2px ink outline with offset, not an accent fill. Primary press scale lives in a `prefers-reduced-motion: no-preference` rule.
- A shell test for that markup.

## Sub-tasks

1. Rebuild the primary nav regions and the wide and narrow placement. Keep one `<main>` and the skip link.
2. Restyle the wordmark, the current item, focus, and the press scale. Leave section switching in `useAppSession`.
3. Add a render test for the nav structure and the current-item classes.

## Acceptance criteria

- [ ] The rendered primary nav has no uppercase wordmark class and is not a column sidebar. Evidence: the new shell test.
- [ ] The current item exposes `aria-current="page"` and does not use `text-accent` or a filled background as the only current marker. Evidence: the shell test.
- [ ] Choosing Sessions, Projects, or Device still renders that `HomePage` section. Evidence: existing session wiring, unchanged, plus `npm test` in `web/`.
- [ ] Press scale is absent under `prefers-reduced-motion: reduce`. Evidence: the CSS rule in the shell.

## Test strategy

Run `npm test` in `web/`. The shell test renders `App` with a paired session and asserts the nav. Pair, projects, and device behavior stay covered by their existing tests. Do not change `useAppSession`.
