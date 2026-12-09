---
id: issue-122
title: Upgrade RichBlockCard with Markdown rendering and diff highlighting
parent: issue-121
branch: issue/issue-121
deps: [issue-121]
source_tasks: [task-003]
domain: ui
---

# issue-122: Upgrade RichBlockCard with Markdown rendering and diff highlighting

## Intent

`RichBlockCard` still renders `markdown` blocks as a raw `<p>` tag and `diff_hunk` blocks as plain monochrome text. Upgrade `RichBlockCard` to render `markdown` via `MarkdownContent`, reuse lazy syntax highlighting for `code_blob`, and color-code `+`, `-`, and `@@` lines in `diff_hunk` using the semantic diff tokens.

## Inputs

- `web/src/components/RichBlockCard.tsx` and `web/src/components/RichBlockCard.test.tsx`.
- `web/src/components/MarkdownContent.tsx` and `web/src/components/CodeBlock.tsx` from `issue-121`.
- `web/src/theme/tokens.css` diff and surface tokens from `issue-118`.

## Outputs

- Updated `web/src/components/RichBlockCard.tsx` delegating `markdown` to `MarkdownContent`, `code_blob` to `CodeBlock` (preserving header/copy/truncation contract), and `diff_hunk` to a line-styled diff renderer (`+` green subtle wash, `-` red subtle wash, `@@` muted header).
- Updated `web/src/components/RichBlockCard.test.tsx` adding coverage for formatted `markdown` blocks and styled `diff_hunk` lines while keeping all existing tests green.

## Sub-tasks

1. Replace `MarkdownBody` in `RichBlockCard.tsx` with `MarkdownContent` and wire `code_blob` highlighting while preserving `article` `aria-label`, Copy button, horizontal scroller, and truncation cue.
2. Add semantic line coloring for `diff_hunk` (`+`, `-`, `@@` lines) inside the horizontal `<pre><code>` scroller.
3. Add tests in `RichBlockCard.test.tsx` for Markdown list/link rendering and diff hunk line styling; verify `DiffDrawer` and `SessionStream` tests remain green.

## Acceptance criteria

- [ ] `RichBlockCard` with `kind: "markdown"` renders lists, links, and inline code as formatted Markdown elements instead of raw `<p>` text. Evidence: `npm --prefix web test -- src/components/RichBlockCard.test.tsx`.
- [ ] `RichBlockCard` with `kind: "diff_hunk"` visually distinguishes `+`, `-`, and `@@` lines using semantic diff classes while keeping horizontal scroll inside the card. Evidence: `npm --prefix web test -- src/components/RichBlockCard.test.tsx`.
- [ ] All existing `RichBlockCard`, `DiffDrawer`, and `SessionStream` tests pass without relaxing any existing assertion (truncation cue, horizontal scroller, clipboard fallback). Evidence: `npm --prefix web test`.

## Test strategy

Run `npm --prefix web test -- src/components/RichBlockCard.test.tsx src/components/DiffDrawer.failure.test.tsx` and `npm --prefix web run typecheck`. Connected features checked: `DiffDrawer` and `SessionStream` `event.block` rows.
