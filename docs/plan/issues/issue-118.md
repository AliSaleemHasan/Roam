---
id: issue-118
title: Refine dark and light theme tokens for tonal elevation
parent: null
branch: issue/issue-118
deps: []
source_tasks: [task-001]
domain: ui
---

# issue-118: Refine dark and light theme tokens for tonal elevation

## Intent

Dark mode currently uses pure `#000000` for both the canvas and card surfaces with harsh `#8a8a8a` borders and monochrome danger/success tokens, making the UI overly black and visually flat. Introduce a calm 3-step charcoal elevation hierarchy, softer structural borders, and restrained WCAG-AA semantic tokens across both dark and light modes.

## Inputs

- `web/src/theme/tokens.css` (existing `:root`, `@media (prefers-color-scheme: dark)`, `@supports (color: light-dark(...))`, and `@theme inline`).
- `web/src/theme/tokens.test.ts` (current palette assertions).
- `docs/plan/plan.md` §3 and §8.

## Outputs

- Updated `web/src/theme/tokens.css` with 3-step dark elevation (`--ground-dark: #111113`, `--surface-dark: #18181b`, `--stage-dark: #202024`, `--surface-code: #141417`), soft borders (`--rule-dark: #2c2c32`, `--rule-strong-dark: #3f3f46`), refined ink (`#ededef` / `#a1a1aa`), link accent (`--color-link`), and restrained semantic danger, success, and diff tokens for both light and dark modes.
- Updated `web/src/theme/tokens.test.ts` locking in the new elevated dark/light tokens and verifying retired washes remain absent.

## Sub-tasks

1. Update `web/src/theme/tokens.css` dark and light variables, `@supports light-dark()`, and `@theme inline` mappings for elevated surfaces, soft borders, link accent, and semantic danger/success/diff colors.
2. Add lightweight syntax-highlighting CSS token variables (`--hl-keyword`, `--hl-string`, `--hl-comment`, `--hl-number`, `--hl-function`, `--hl-type`) matching both light and dark themes.
3. Update `web/src/theme/tokens.test.ts` to assert the elevated charcoal dark tokens and light-mode parity.

## Acceptance criteria

- [ ] `web/src/theme/tokens.css` defines distinct dark-mode canvas (`#111113`), surface (`#18181b`), subtle surface (`#202024`), code well (`#141417`), and soft hairline border (`#2c2c32`) with light-mode parity and no pure `#000000` dark canvas. Evidence: `npm --prefix web test -- src/theme/tokens.test.ts`.
- [ ] Semantic tokens for `--color-link`, `--color-danger*`, `--color-success*`, diff additions/deletions, and syntax classes exist in both `@media (prefers-color-scheme: dark)` and `light-dark()`. Evidence: `npm --prefix web test -- src/theme/tokens.test.ts`.
- [ ] All existing `web/` component and chrome tests (`SessionsPanel`, `SessionsMenu`, `VoiceInputBar`, `PairPage`, `ProjectsPanel`) remain green with no broken token references. Evidence: `npm --prefix web run typecheck && npm --prefix web test`.

## Test strategy

Run `npm --prefix web test` and `npm --prefix web run typecheck && npm --prefix web run build`. Confirm `tokens.test.ts` and all connected screen tests (`pairProjectsDevice.chrome.test.tsx`, `SessionsPanel.*.test.tsx`, `RichBlockCard.test.tsx`) pass with zero warnings.
