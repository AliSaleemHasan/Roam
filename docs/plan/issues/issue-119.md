---
id: issue-119
title: Add marked lexer and safe React Markdown block renderer
parent: null
branch: issue/issue-119
deps: []
source_tasks: [task-002]
domain: ui
---

# issue-119: Add marked lexer and safe React Markdown block renderer

## Intent

Assistant responses and markdown blocks currently render as plain unformatted text. Add `marked` and build a pure-React token renderer powered by `marked.lexer` that safely renders core Markdown blocks and inline formatting without `dangerouslySetInnerHTML`.

## Inputs

- `web/package.json` (React 19, Tailwind v4, Vitest).
- `docs/plan/plan.md` §3, §4, §7, and §10.

## Outputs

- `marked` added to `web/package.json` and `web/package-lock.json`.
- `web/src/components/MarkdownContent.tsx` rendering `marked.lexer` tokens for paragraphs, headings (`h1`–`h4`), inline emphasis/strong/del/code, blockquotes, horizontal rules, and fenced code fallback.
- `web/src/components/MarkdownContent.test.tsx` unit test suite covering core blocks, inline formatting, and XSS safety.

## Sub-tasks

1. Install `marked` in `web/` and configure `marked.lexer` with GFM enabled (`gfm: true`, `breaks: false`).
2. Implement `MarkdownContent.tsx` mapping core block and inline tokens to styled React elements, escaping raw `html` tokens as literal text.
3. Add `MarkdownContent.test.tsx` verifying headings, paragraphs, bold/italic/inline-code, blockquotes, malformed mid-stream input, and escaped raw HTML.

## Acceptance criteria

- [ ] `MarkdownContent` renders headings, paragraphs, bold, italic, strikethrough, inline code, blockquotes, and horizontal rules as semantic HTML elements via React without `dangerouslySetInnerHTML`. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx`.
- [ ] Raw HTML tokens (e.g. `<script>alert(1)</script>`, `<img onerror=...>`) render as escaped literal text with zero injected DOM elements. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx`.
- [ ] Incomplete mid-stream Markdown (unclosed bold, unclosed fence) renders cleanly without throwing. Evidence: `npm --prefix web test -- src/components/MarkdownContent.test.tsx` and `npm --prefix web run typecheck`.

## Test strategy

Run `npm --prefix web test -- src/components/MarkdownContent.test.tsx` and `npm --prefix web run typecheck && npm --prefix web run build`. Confirm bundle builds cleanly and zero `dangerouslySetInnerHTML` usage exists in `MarkdownContent.tsx`.
