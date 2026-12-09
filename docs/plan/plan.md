# Roam — rich streaming Markdown and refined dark UI

## 1. Executive summary and problem statement

Roam's mobile PWA renders streamed assistant responses as raw `<span>` text (`SessionStream.tsx`) and `markdown` rich blocks as raw `<p>` text (`RichBlockCard.tsx`). Bullet lists, Markdown links, tables, and fenced code blocks appear as unformatted plain text, making agent output hard to scan on a phone. At the same time, the dark theme uses pure `#000000` for both the canvas and elevated surfaces with harsh `#8a8a8a` borders and monochrome semantic tokens, which creates halation and leaves cards, code blocks, and errors visually flat.

This plan ships a fast, block-memoized streaming Markdown renderer powered by `marked`'s pure-JS lexer (`marked.lexer`) with lazy syntax highlighting (`highlight.js/lib/core`), wires it into `SessionStream` and `RichBlockCard`, and upgrades `web/src/theme/tokens.css` to a calm 3-step charcoal elevation hierarchy with restrained semantic tokens following modern dark-mode UI practices.

Non-goals:

- No A2UI protocol, custom LLM JSON schema, or second-pass LLM rewriting. Agents keep streaming standard Markdown over existing websocket frames.
- No Go daemon, SQLite schema, REST API, or websocket frame changes.
- No marketing `site/` redesign; this slice targets the mobile PWA in `web/`.
- No heavy math/diagram runtimes (KaTeX, Mermaid) or full-bundle Shiki grammars in v1.
- No `dangerouslySetInnerHTML` for arbitrary Markdown HTML; all tokens render as safe React elements.
- Do not merge to `main`. Land on `merge/progress-till-now`.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| Elevated charcoal dark tokens + refined light tokens | Yes | — | Eliminates pure `#000000` flat void and harsh `#8a8a8a` hairlines |
| Fast `marked.lexer` React renderer (headings, lists, links, inline code, blockquotes, tables) | Yes | — | Fixes unreadable raw Markdown links, lists, and prose with ~12 KB gzipped overhead |
| Block-level `React.memo` streaming optimization | Yes | — | Only the last open block re-renders per token chunk; keeps 60fps on mobile |
| Fenced code block cards with copy, horizontal scroll, expand/collapse | Yes | — | Turns raw code text into readable, copyable blocks |
| Lazy `highlight.js/lib/core` syntax highlighting on closed fences | Yes | — | Zero main-thread lag during streaming; grammars load on demand |
| Upgraded `RichBlockCard` (`markdown` + color-coded `diff_hunk` lines) | Yes | — | Removes raw `<p>` markdown rendering and makes diffs scannable |
| KaTeX math or Mermaid diagram rendering | No | If users request math/diagrams | Adds large bundle weight to the embedded PWA |
| A2UI interactive custom agent widgets | No | If agents adopt A2UI natively | External CLI agents emit Markdown, not A2UI JSON |
| User-selectable manual theme switcher | No | Later settings menu | System `prefers-color-scheme` already drives light/dark parity |

## 3. System architecture

All changes live inside the React 19 + Vite + Tailwind CSS v4 PWA in `web/src/`. The Go daemon continues streaming `event.chunk` (`stream: "assistant"`) and `event.block` frames unchanged over the existing WebSocket.

1. **Theme layer (`web/src/theme/tokens.css`)**: Defines semantic light/dark CSS variables mapped into Tailwind `@theme inline`: 3-step tonal elevation (`--color-canvas`, `--color-surface`, `--color-surface-subtle`, `--surface-code`), soft borders (`--color-border`, `--color-border-strong`), readable ink hierarchy (`--color-fg`, `--color-fg-muted`), link accent (`--color-link`), and restrained semantic danger/success/diff colors.
2. **Markdown pipeline (`web/src/components/MarkdownContent.tsx`)**: Calls `marked.lexer(text)` to obtain top-level GFM tokens. Completed blocks (every token before the final open token when streaming) are rendered through `React.memo`-wrapped block components keyed by stable block index, so incoming chunks only re-render the trailing block. Raw HTML tokens are escaped as literal text; link URLs are sanitized to `http:`, `https:`, and `mailto:` only.
3. **Code & diff rendering (`web/src/components/CodeBlock.tsx`, `web/src/components/RichBlockCard.tsx`)**: Fenced code blocks from Markdown and `code_blob` rich blocks share `CodeBlock`, which renders plain monospace immediately while streaming and triggers a dynamic `import()` of the matching `highlight.js/lib/core` language grammar once settled. `diff_hunk` blocks style `+`, `-`, and `@@` lines with semantic diff tokens.
4. **Stream & conversation surfaces (`web/src/components/SessionStream.tsx`, `web/src/components/VoiceInputBar.tsx`, `web/src/pages/SessionsPanel.tsx`)**: Assistant turns render via `<MarkdownContent />` inside the existing `@tanstack/react-virtual` list (`measureElement`), while user bubbles, composer bar, and session menus pick up the refined elevated surfaces and soft borders.

Trust boundary: Agent output is treated as untrusted text from the remote coding session. Rendering tokens directly to React nodes without `dangerouslySetInnerHTML` and blocking `javascript:`/`data:` link schemes prevents XSS in the paired PWA origin.

```mermaid
flowchart LR
  ws[WebSocket event.chunk / event.block]
  stream[SessionStream virtualizer]
  md[MarkdownContent + marked.lexer]
  memo[Memoized settled blocks]
  code[CodeBlock + lazy highlight.js]
  rich[RichBlockCard markdown / code / diff]
  tokens[tokens.css 3-step dark & light palette]

  ws --> stream
  stream --> md
  stream --> rich
  md --> memo
  memo --> code
  rich --> md
  rich --> code
  tokens -. styles .-> stream
  tokens -. styles .-> md
  tokens -. styles .-> code
  tokens -. styles .-> rich
```

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Markdown parser | `marked` (`marked.lexer` only) | `streamdown` (~152 KB gzipped), `react-markdown` + `remark-gfm` (~35 KB+ gzipped) | ~12 KB gzipped, sub-ms GFM tokenization, zero `dangerouslySetInnerHTML` when mapped to React elements, trivial block-level memoization for React 19 streaming |
| Syntax highlighting | `highlight.js/lib/core` with dynamic `import()` for ~12 core languages | Full `shiki` bundle, `rehype-highlight` | Keeps initial PWA bundle tiny, highlights only settled blocks asynchronously, never blocks streaming frames |
| Styling & dark UI elevation | CSS custom properties in `web/src/theme/tokens.css` + Tailwind v4 `@theme inline` | Hardcoded Tailwind slate/zinc utility classes scattered across components | Single source of truth for light/dark parity, zero runtime overhead, easy to verify via `tokens.test.ts` |
| Virtualized stream | Existing `@tanstack/react-virtual` | Unvirtualized list | Already handles long sessions smoothly; block memoization prevents height-measurement thrashing |

## 5. Data models

No backend or SQLite data model changes. All existing `sessions`, `events`, and `permission_prompts` tables remain untouched.

Client-side TypeScript view types added in `web/src/components/`:
- `MarkdownContentProps`: `{ readonly text: string; readonly streaming?: boolean; readonly className?: string }`
- `CodeBlockProps`: `{ readonly code: string; readonly language?: string; readonly title?: string; readonly streaming?: boolean; readonly collapsible?: boolean }`

```mermaid
erDiagram
  APPLIED_SERVER_EVENT ||--o{ MARKDOWN_BLOCK : parses_into
  MARKDOWN_BLOCK ||--o| CODE_BLOCK : fenced_code
  APPLIED_SERVER_EVENT ||--o| RICH_BLOCK_CARD : event_block
  APPLIED_SERVER_EVENT {
    number id
    string type
    string stream
    string text
  }
  MARKDOWN_BLOCK {
    number index
    string type
    string raw
    boolean settled
  }
  CODE_BLOCK {
    string language
    string code
    boolean highlighted
  }
```

## 6. API and event contracts

No HTTP API or WebSocket protocol changes.
- Consumes existing `event.chunk` (`stream: "assistant"`, `text: string`) merged into assistant turns by `sessionDisplayRows` in `SessionStream.tsx`.
- Consumes existing `event.block` (`block: { kind: "markdown" | "code_blob" | "diff_hunk" | "terminal", title?, language?, content }`).
- Auth, error documents (RFC 9457 `application/problem+json`), and idempotency are unchanged.

## 7. Errors and resilience

- **Incomplete / malformed streaming Markdown**: Unclosed fences, partial tables, or broken links mid-stream never throw; `marked.lexer` degrades gracefully to paragraph/code tokens and re-parses only the trailing block as chunks arrive.
- **Unknown or failed highlight language import**: If a code fence names an unknown language or a dynamic grammar import fails, `CodeBlock` silently falls back to clean plain monospace text with no console errors.
- **Unsafe URLs or raw HTML**: Raw HTML tokens render as escaped literal text; links with non-`http:`/`https:`/`mailto:` schemes render as plain text instead of `<a>` tags.
- **Clipboard failure**: `CodeBlock` preserves `RichBlockCard`'s existing clipboard error fallback (`Copy failed` state).
- **Oversized code blocks / wide tables**: Horizontal `overflow-x-auto` stays strictly inside the block/table container so the phone viewport (`390px`) never scrolls horizontally. Long code blocks truncate at 16 lines with a `Show all N lines` / `Collapse` toggle.

## 8. Testing

Testing pyramid for `web/`:
- **Unit & component tests (Vitest + Testing Library)**:
  - `web/src/theme/tokens.test.ts`: Asserts elevated charcoal dark ground (`#111113`), distinct elevated surface (`#18181b`), subtle surface (`#202024`), soft border (`#2c2c32`), semantic danger/success tokens, and light-mode parity.
  - `web/src/components/MarkdownContent.test.tsx`: Verifies headings, bullet/ordered/task lists, safe clickable links, blocked `javascript:` URLs, escaped raw HTML, inline code, GFM tables inside horizontal scrollers, fenced code blocks, and memoization stability across appended streaming chunks.
  - `web/src/components/CodeBlock.test.tsx`: Verifies language header, copy button feedback, horizontal scrolling on wide lines, expand/collapse on >16-line blocks, plain-text render while `streaming={true}`, and async syntax highlighting once settled.
  - `web/src/components/RichBlockCard.test.tsx` & `web/src/components/SessionStream.assistant.test.tsx`: Existing tests stay green; new tests verify `markdown` blocks render formatted HTML elements, `diff_hunk` lines get semantic addition/deletion styling, and streamed assistant chunks render Markdown without breaking turn-merging or virtualization.
- **Typecheck & production build**: `npm --prefix web run typecheck && npm --prefix web run build` and `npm --prefix web test`.
- **Real browser UI & visual verification**: `.agents/skills/verify-roam/scripts/control-roam.sh web -- build`, `.agents/skills/verify-roam/scripts/control-roam.sh web -- test`, and `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web` capturing desktop (`1280x800`) and mobile (`390x844`) dark/light screenshots with zero console/page errors.
- **Connected features sharing the same screen/tokens/stream**:
  - `SessionStream` virtualization, `ResponseMark` ("Responding"), `PermissionCard`, `TerminalView`, `DiffDrawer`: verified via `npm --prefix web test` (`SessionStream.assistant.test.tsx`, `SessionStream.thinking.test.tsx`, `SessionStream.terminal.test.tsx`, `PermissionCard.test.tsx`, `DiffDrawer.failure.test.tsx`).
  - `SessionsPanel`, `SessionsMenu`, `VoiceInputBar`, `PairPage`, `ProjectsPanel`: verified via `npm --prefix web test` (`SessionsPanel.*.test.tsx`, `SessionsMenu.fullpage.test.tsx`, `VoiceInputBar.*.test.tsx`, `pairProjectsDevice.chrome.test.tsx`) and `verify-roam` UI run.
- **Not tested in v1**: Automated visual pixel-diff snapshots (manual inspection of surviving PNG screenshots from `verify-roam` is used instead).

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Refine dark and light design tokens for tonal elevation | — | Elevated charcoal dark palette (`#111113` / `#18181b` / `#202024`), soft borders, restrained semantic accents, updated `tokens.test.ts` |
| task-002 | Build block-memoized Markdown renderer with marked lexer | — | Install `marked`, build safe React token renderer (lists, links, inline code, tables, headings, blockquotes) with memoized settled blocks |
| task-003 | Add lazy syntax highlighting and upgrade code/diff cards | task-001, task-002 | Shared `CodeBlock` with lazy `highlight.js/lib/core` grammars, copy + expand/collapse, upgrade `RichBlockCard` markdown and diff lines |
| task-004 | Wire streaming Markdown into SessionStream and polish UI | task-001, task-003 | Render assistant turns via `MarkdownContent`, polish conversation/composer surfaces, run full `web` tests + `verify-roam` browser screenshots |

## 10. Security and compliance

- **XSS prevention**: Never pass Markdown output through `dangerouslySetInnerHTML`. Render `marked.lexer` tokens as React elements; render `html` tokens as plain escaped text; allow only `http:`, `https:`, and `mailto:` link protocols and add `rel="noopener noreferrer" target="_blank"`.
- **No external network requests**: `marked` and `highlight.js/lib/core` language modules are bundled locally into `web/dist/` by Vite; no CDN calls.
- **Out of scope**: Backend authn/z, pairing cookie changes, and agent sandboxing (unchanged).

## 11. Rollout and operations

- **Build & embed**: `npm --prefix web run build` outputs to `web/dist/`, which `make build` embeds into `./bin/roam`.
- **Dependencies**: Adds `marked` and `highlight.js` (core + selected language modules only, code-split by Vite) to `web/package.json`.
- **Migrations / feature flags**: None.
- **Rollback**: Revert the frontend commits on `merge/progress-till-now` and rebuild `web/dist/`.
