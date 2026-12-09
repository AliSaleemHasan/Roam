---
id: issue-125
title: Preserve ACP agent/thought streams and render file links cleanly
parent: null
branch: issue/issue-125
deps: []
source_tasks: [task-002]
domain: ui
---

# issue-125: Preserve ACP agent/thought streams and render file links cleanly

## Intent

ACP agents emit `event.chunk` with `stream: "agent"` and `stream: "thought"`, but `wsClient.ts` drops both to `null`, so `SessionStream.tsx` never merges ACP chunks into `MarkdownContent` (leaving raw lists, links, and code blocks as unmerged `<span>` text on both live and historical sessions). In addition, `MarkdownContent.tsx` drops `file://` and relative file-path Markdown links instead of rendering them as clean file chips.

## Inputs

- `web/src/realtime/wsClient.ts` (`ChunkStream`, `readChunkStream`).
- `web/src/components/SessionStream.tsx` (`isAssistantChunk`, `isSettleChunk`, `sessionDisplayRows`).
- `web/src/components/MarkdownContent.tsx` (`sanitizeHref`, `renderLink`).
- `internal/agent/acp.go` (emits `"agent"` and `"thought"`).

## Outputs

- Updated `web/src/realtime/wsClient.ts` extending `ChunkStream` to `"terminal" | "assistant" | "agent" | "thought"`.
- Updated `web/src/components/SessionStream.tsx` treating both `"assistant"` and `"agent"` as merged assistant Markdown turns, keeping `"thought"` chunks out of the raw prose transcript (routing them to thinking status), and counting `"agent"`/`"thought"` in `isSettleChunk`.
- Updated `web/src/components/MarkdownContent.tsx` rendering `file://` and relative repo-path links as clean inert monospace file pills (`<code>` with subtle surface styling and path `title`) while keeping `http:`/`https:`/`mailto:` as clickable `<a>` links and blocking `javascript:`/`data:` as plain text.
- New tests: `web/src/realtime/wsClient.acpStreams.test.ts`, `web/src/components/MarkdownContent.files.test.tsx`, and `web/src/components/SessionStream.acp.test.tsx`.

## Sub-tasks

1. Extend `ChunkStream` and `readChunkStream` in `web/src/realtime/wsClient.ts` to preserve `"agent"` and `"thought"`.
2. Update `web/src/components/SessionStream.tsx` to merge consecutive `"assistant"` / `"agent"` chunks into `MarkdownContent` turns and exclude raw `"thought"` chunks from the main prose list.
3. Add safe local file-reference pill rendering in `web/src/components/MarkdownContent.tsx` for `file://` and relative file paths (`src/foo.ts`, `web/src/App.tsx#L10`) without emitting `<a href="file://...">`.

## Acceptance criteria

- [ ] `wsClient.ts` preserves `stream: "agent"` and `stream: "thought"` on parsed `event.chunk` frames (live and replay). Evidence: `npm --prefix web test -- src/realtime/wsClient.acpStreams.test.ts`.
- [ ] `SessionStream` merges consecutive `stream: "agent"` chunks into a single `MarkdownContent` turn rendering lists, links, and `CodeBlock`s, while `stream: "thought"` chunks do not leak as raw text rows in the transcript. Evidence: `npm --prefix web test -- src/components/SessionStream.acp.test.tsx`.
- [ ] `MarkdownContent` renders `[App.tsx](file:///path/App.tsx)` and `[App.tsx](web/src/App.tsx#L10)` as clean styled monospace file chips (zero `<a href="file://...">`, zero raw `](` syntax), while `javascript:`/`data:` remain plain text. Evidence: `npm --prefix web test -- src/components/MarkdownContent.files.test.tsx`.
- [ ] All existing `wsClient`, `MarkdownContent`, `SessionStream`, and `RichBlockCard` tests remain green. Evidence: `npm --prefix web run typecheck && npm --prefix web test`.

## Test strategy

Run `npm --prefix web run typecheck`, `npm --prefix web test`, and `npm --prefix web run build`. Connected features checked: `wsClient` replay/live frames, `SessionStream` assistant/thinking/terminal/markdown suites, and `MarkdownContent` GFM/security suites.
