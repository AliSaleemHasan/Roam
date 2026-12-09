---
id: issue-123
title: Wire streaming Markdown into SessionStream and polish chat surfaces
parent: null
branch: issue/issue-123
deps: [issue-118, issue-122]
source_tasks: [task-004]
domain: ui
---

# issue-123: Wire streaming Markdown into SessionStream and polish chat surfaces

## Intent

Assistant turns in `SessionStream.tsx` still render as a raw `<span>{event.text}</span>`, and chat/composer surfaces need cohesive elevation and spacing with the refined dark palette. Wire `MarkdownContent` into assistant rows with streaming state awareness, polish conversation and composer visual hierarchy, and verify the real built PWA in headless Chrome.

## Inputs

- `web/src/components/SessionStream.tsx`, `web/src/components/SessionStream.assistant.test.tsx`, `web/src/components/SessionStream.thinking.test.tsx`.
- `web/src/components/VoiceInputBar.tsx` and `web/src/pages/SessionsPanel.tsx`.
- `web/src/components/MarkdownContent.tsx` and `web/src/theme/tokens.css` from `issue-118` and `issue-122`.

## Outputs

- Updated `web/src/components/SessionStream.tsx` rendering assistant rows via `<MarkdownContent text={row.text} streaming={isTailStreaming} />` with comfortable prose typography and vertical spacing between turns.
- Polished elevated surface/border classes on user prompt bubbles, `VoiceInputBar` composer, and `SessionsPanel` chrome so dark mode has crisp visual depth without looking overly black.
- Extended `web/src/components/SessionStream.assistant.test.tsx` covering streamed Markdown lists, links, and fenced code blocks inside virtualized turns.
- Surviving browser verification screenshots and report from `verify-roam`.

## Sub-tasks

1. Render `kind === "assistant"` rows in `SessionStream.tsx` via `MarkdownContent` (passing `streaming` for the active in-flight tail row only) while keeping `event.input`, `event.error`, `event.block`, `ResponseMark`, and `TerminalView` intact.
2. Refine surface elevation, border softness, and turn spacing in `SessionStream.tsx`, `VoiceInputBar.tsx`, and `SessionsPanel.tsx` using the updated tokens from `issue-118`.
3. Add streamed Markdown tests to `SessionStream.assistant.test.tsx` and run full `web` tests, production build, and `verify-roam` UI browser verification.

## Acceptance criteria

- [ ] Consecutive assistant `event.chunk` frames merge into one turn and render Markdown lists, clickable links, and fenced code blocks cleanly inside the virtualized `SessionStream`. Evidence: `npm --prefix web test -- src/components/SessionStream.assistant.test.tsx`.
- [ ] Connected features (`ResponseMark`, `PermissionCard`, `TerminalView`, `DiffDrawer`, `VoiceInputBar`, `SessionsMenu`, `SessionsPanel`) pass all existing unit and integration tests with zero regressions. Evidence: `npm --prefix web run typecheck && npm --prefix web test`.
- [ ] Production PWA bundle builds cleanly and passes `verify-roam` headless Chrome E2E across mobile (`390x844`) and desktop (`1280x800`) viewports with zero console/page errors and surviving screenshots inspected. Evidence: `.agents/skills/verify-roam/scripts/control-roam.sh web -- build`, `... web -- test`, and `... ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web`.

## Test strategy

Run `npm --prefix web run typecheck`, `npm --prefix web test`, `npm --prefix web run build`, and `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web` (followed by `cleanup`). Proof artifacts: test output, Vite build output, `ui-report.json`, and dark/light PNG screenshots in `$ROAM_VERIFY_EVIDENCE/ui/`.
