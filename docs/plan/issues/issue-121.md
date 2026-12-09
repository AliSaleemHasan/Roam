---
id: issue-121
title: Add lazy highlight.js code block renderer with copy and expand
parent: null
branch: issue/issue-121
deps: [issue-118, issue-120]
source_tasks: [task-003]
domain: ui
---

# issue-121: Add lazy highlight.js code block renderer with copy and expand

## Intent

Code blocks in streamed Markdown currently appear as raw text with no language label, copy button, horizontal scroller, or syntax highlighting. Build a shared `CodeBlock` component using `highlight.js/lib/core` with lazy-loaded language grammars that renders plain monospace while streaming and highlights asynchronously once settled.

## Inputs

- `web/src/theme/tokens.css` syntax and code-surface tokens from `issue-118`.
- `web/src/components/MarkdownContent.tsx` from `issue-120`.
- `web/src/components/RichBlockCard.tsx` copy button and 16-line preview behavior.

## Outputs

- `highlight.js` added to `web/package.json` (imported via `highlight.js/lib/core` + dynamic language loaders only).
- `web/src/components/CodeBlock.tsx` with recessed code-well header (language/title + Copy button with 2s feedback), horizontal scroll (`overflow-x-auto`), 16-line collapse with `Show all N lines` / `Collapse` toggle, and lazy syntax highlighting for ~12 common languages.
- `web/src/components/MarkdownContent.tsx` wired to render fenced `code` tokens through `CodeBlock`.
- `web/src/components/CodeBlock.test.tsx`.

## Sub-tasks

1. Add `highlight.js` to `web/package.json` and create a lazy grammar loader (`highlight.js/lib/core` + dynamic `import()` map for `typescript`, `javascript`, `go`, `python`, `bash`, `json`, `yaml`, `css`, `xml`, `sql`, `rust`, `diff`).
2. Implement `CodeBlock.tsx` using the refined code-well tokens, Copy button, horizontal scroll, >16-line expand/collapse toggle, plain-text fast path while `streaming={true}`, and safe fallback on unknown languages.
3. Wire fenced `code` tokens in `MarkdownContent.tsx` to `CodeBlock` and add `CodeBlock.test.tsx`.

## Acceptance criteria

- [ ] Fenced code blocks in `MarkdownContent` render via `CodeBlock` with language label, working Copy button (`Copy` -> `Copied` / `Copy failed`), and internal `overflow-x-auto`. Evidence: `npm --prefix web test -- src/components/CodeBlock.test.tsx src/components/MarkdownContent.test.tsx`.
- [ ] Blocks over 16 lines show a truncation cue and toggle between preview and full content via `Show all` / `Collapse`. Evidence: `npm --prefix web test -- src/components/CodeBlock.test.tsx`.
- [ ] While `streaming={true}`, `CodeBlock` renders plain monospace without invoking syntax highlighting; once `streaming={false}`, supported languages highlight asynchronously and unknown languages fall back cleanly with zero errors. Evidence: `CodeBlock.test.tsx` + `npm --prefix web run build` showing code-split language chunks.

## Test strategy

Run `npm --prefix web test -- src/components/CodeBlock.test.tsx src/components/MarkdownContent.test.tsx` and `npm --prefix web run build`. Inspect Vite build output to confirm `highlight.js` language grammars are code-split rather than inflating the main entry chunk.
