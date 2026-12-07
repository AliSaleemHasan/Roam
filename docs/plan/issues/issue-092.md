---
id: issue-092
title: Restyle pair, projects, and device
parent: null
branch: issue/issue-092
deps: [issue-091]
source_tasks: [task-003]
domain: ui
---

# issue-092: Restyle pair, projects, and device

## Intent

Pair, projects, and device still sit in rounded cards with uppercase labels, accent buttons, and emerald or red panels. Restyle those three screens to the site: left-aligned text, hairline rules, ink primary buttons, and a sentence for success or failure.

## Inputs

- `web/src/pages/PairPage.tsx`, `web/src/pages/ProjectsPanel.tsx`, `web/src/pages/HomePage.tsx`.
- Site buttons in `site/src/styles/landing.css`: 1px ink border, ink fill, ground text, `min-height: 2.75rem`, radius about `0.25rem`.
- Existing empty sentences. Do not rewrite them.

## Outputs

- Those three files drop `rounded-2xl`, `shadow-sm`, uppercase tracking labels, accent fills, and success or danger washes.
- Primary actions stay buttons with the same accessible names. Errors stay `role="alert"` and include the same sentence, drawn in ink with a rule, not a red panel.
- Pair success is a sentence, not an emerald card. The device page drops the colored status dot.

## Sub-tasks

1. Restyle layout, empty, loading, and error regions on the three screens. Keep every handler.
2. Move primary and secondary buttons onto the site button rules, including the 44px minimum target.
3. Confirm existing pair and project tests still find the same names and still submit.

## Acceptance criteria

- [ ] Pair, projects, and device render no uppercase label class and no success or danger wash class. Evidence: existing render tests plus a class assertion where a test already inspects markup.
- [ ] Pair submit, project create, and the invalid-path block still call the same handlers. Evidence: `PairPage` and `ProjectsPanel` Vitest.
- [ ] Alerts stay `role="alert"` and keep their current sentences. Evidence: those tests.
- [ ] `npm test` in `web/` passes. Empty copy is unchanged.

## Test strategy

Run `npm test` in `web/`. Connected screens are the shell nav from issue-091 and the session list, which this issue does not edit. Device details still come from the paired session prop.
