---
id: issue-126
title: Show immediate working and thinking indicator on prompt submit
parent: null
branch: issue/issue-126
deps: [issue-125]
source_tasks: [task-003]
domain: ui
---

# issue-126: Show immediate working and thinking indicator on prompt submit

## Intent

When a user sends a prompt, there is no clear immediate feedback that the agent is working in the background—especially while the HTTP POST is in flight, when resuming a paused session, or while ACP `stream: "thought"` chunks are arriving. Show a clear, calm "Working…" / "Thinking…" indicator immediately upon submit that stays visible until the turn settles or errors.

## Inputs

- `web/src/components/SessionStream.tsx` (`ResponseMark`, `responseTurn`, `showResponding`).
- `web/src/components/SessionStream.css` (motion-safe animation).
- `web/src/pages/SessionsPanel.tsx` and `web/src/components/VoiceInputBar.tsx` (prompt send lifecycle).
- `issue-125` ACP `"agent"` and `"thought"` stream handling.

## Outputs

- Updated `web/src/components/VoiceInputBar.tsx` and `web/src/pages/SessionsPanel.tsx` tracking in-flight `pendingSend` state (set immediately on text/voice submit, cleared once the POST settles or fails) and passing `pendingSend` to `SessionStream`.
- Updated `web/src/components/SessionStream.tsx` and `SessionStream.css` rendering an unmistakable, calm working indicator (`role="status"`, `aria-live="polite"`) with a motion-safe pulse dot and contextual label (`Working…` while waiting for output / POST in flight, `Thinking…` while `stream: "thought"` is active, `Responding` while text is streaming), pinned clearly inside the stream bottom band so it is never hidden off-screen.
- New test `web/src/components/SessionStream.working.test.tsx`.

## Sub-tasks

1. Expose `onSendingChange?: (sending: boolean) => void` on `VoiceInputBar` and wire `pendingSend` state from `SessionsPanel` into `SessionStream`.
2. Upgrade `ResponseMark` and turn-activity detection in `SessionStream.tsx` so `pendingSend`, in-flight `event.input`, and active `stream: "thought"` all show clear, accessible Working/Thinking presence (honoring `prefers-reduced-motion`) and clear cleanly on settle or `event.error`.
3. Add `web/src/components/SessionStream.working.test.tsx` verifying immediate Working state on `pendingSend`, Thinking label during `stream: "thought"`, and clean dismissal on settle or error.

## Acceptance criteria

- [ ] Sending a prompt shows a visible Working status indicator immediately (`pendingSend={true}`), even before the server echoes `event.input` or flips session status to `running`. Evidence: `npm --prefix web test -- src/components/SessionStream.working.test.tsx`.
- [ ] While `stream: "thought"` chunks arrive on an active turn, the indicator clearly communicates `Thinking` without dumping raw thought text into the conversation list; once reply chunks settle or `event.error` arrives, the indicator clears. Evidence: `npm --prefix web test -- src/components/SessionStream.working.test.tsx`.
- [ ] All existing `SessionStream.thinking.test.tsx`, `VoiceInputBar.*.test.tsx`, and `SessionsPanel.*.test.tsx` tests pass without modification (preserving `prefers-reduced-motion` and existing `Responding` accessibility behavior). Evidence: `npm --prefix web run typecheck && npm --prefix web test`.

## Test strategy

Run `npm --prefix web run typecheck`, `npm --prefix web test`, and `npm --prefix web run build`. Connected features checked: `SessionStream.thinking.test.tsx`, `VoiceInputBar.feedback.test.tsx`, `SessionsPanel.composer.test.tsx`, and `SessionsPanel.status.test.tsx`.
