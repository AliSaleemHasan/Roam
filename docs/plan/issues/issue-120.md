---
id: issue-120
title: Add block-level memoization and GFM lists, tables, and safe links
parent: issue-119
branch: issue/issue-119
deps: [issue-119]
source_tasks: [task-002]
domain: ui
---

# issue-120: Add block-level memoization and GFM lists, tables, and safe links

## Intent

Model outputs frequently contain bulleted lists of links, task lists, and GFM tables streamed token-by-token. Extend `MarkdownContent` to render clean lists, sanitized clickable links, and horizontally scrollable tables, while memoizing settled blocks so streaming updates only re-render the trailing open block.

## Inputs

- `web/src/components/MarkdownContent.tsx` and `web/src/components/MarkdownContent.test.tsx` from `issue-119`.
- `docs/plan/plan.md` §3, §7, and §10.

## Outputs

- Updated `web/src/components/MarkdownContent.tsx` supporting `list` (ordered, unordered, nested, task checkboxes), `link` (protocol allowlist `http:`/`https:`/`mailto:`), `table` (inside `overflow-x-auto`), and `React.memo`-wrapped settled block components keyed by stable block index.
- Expanded `web/src/components/MarkdownContent.test.tsx` covering lists, safe/unsafe links, tables, and streaming block memoization.

## Sub-tasks

1. Implement styled `list`/`list_item` (including task checkboxes), `table` (wrapped in an `overflow-x-auto` container), and `link` rendering with strict `http:`/`https:`/`mailto:` protocol sanitization and `target="_blank" rel="noopener noreferrer"`.
2. Wrap top-level block renderers in `React.memo` comparing `token.raw` and `streaming` state so settled blocks do not re-render when new text appends to the final block.
3. Add unit tests verifying list/link/table rendering, blocked `javascript:` and `data:` URLs, and that settled blocks stay memoized during simulated chunk streaming.

## Acceptance criteria

- [ ] Unordered, ordered, nested, and task lists render as styled `<ul>`/`<ol>`/`<li>` elements with clean clickable links instead of raw `[label](url)` syntax. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx`.
- [ ] Links with `javascript:` or `data:` schemes render as plain text without an `<a>` tag; valid `https:`/`http:`/`mailto:` links include `rel="noopener noreferrer"`. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx`.
- [ ] GFM tables render inside a card/container with `overflow-x-auto` so narrow `390px` viewports do not scroll horizontally. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx`.
- [ ] Appending text to a streaming message re-renders only the trailing block while earlier settled blocks remain memoized. Evidence: render-count assertion in `MarkdownContent.test.tsx`.

## Test strategy

Run `npm --prefix web test -- src/components/MarkdownContent.test.tsx` and `npm --prefix web run typecheck`. Verify render-count memoization test passes deterministically in Vitest.
