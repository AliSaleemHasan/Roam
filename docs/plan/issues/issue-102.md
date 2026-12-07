---
id: issue-102
title: Make the composer one phone row
parent: null
branch: issue/issue-102
deps: [issue-101]
source_tasks: [task-005]
domain: ui
---

# issue-102: Make the composer one phone row

## Intent

`VoiceInputBar` is a stacked form: a prompt, Press to speak, and Send. On the full-page session it should be one row that is easy to type into.

## Inputs

- `web/src/components/VoiceInputBar.tsx` after issue-101. Do not edit `SessionsPanel` in this issue.
- `sessionControls.chrome.test.tsx` expects the visible word Prompt, a quiet Press to speak button, and a Send button with `min-h-11`, `rounded`, `border`, `bg-fg`, and `text-canvas`, and no danger or accent wash.
- The harness `fillVoiceComposer` and `clickVoiceSend` find a form that has a textarea and a submit button whose text is Send or Sending….

## Outputs

- One row: Press to speak, a growing textarea labeled Prompt, and Send. The row sits at the bottom of the session column and does not stack a second bar on the shell nav.
- The textarea grows with the text and then scrolls, so the transcript keeps room. Send stays the ink button. Press to speak stays the quiet control.
- Send submits. Enter sends only when it is not composing: ignore the key when `event.isComposing` or `event.keyCode === 229`, and `preventDefault` so the textarea does not also insert a newline. Shift+Enter inserts a newline.
- No new color, font, or icon set.

## Sub-tasks

1. Lay the existing controls out in one row and let the textarea grow to a capped height.
2. Add the IME-safe Enter behavior without removing the Send submit button.
3. Keep the chrome test green. Add a test that the three controls share one row and that a composing Enter does not submit.

## Acceptance criteria

- [ ] The composer exposes Prompt, Press to speak, and Send, and Send still has the ink classes the chrome test lists. Evidence: `sessionControls.chrome.test.tsx` without an edit.
- [ ] Those three controls are in one form row, and the textarea is the flexible middle. Evidence: a new VoiceInputBar test.
- [ ] A composing Enter does not call the send path, and a plain Enter does. Evidence: the same test.
- [ ] The harness can still set the textarea and click Send. Evidence: `control-roam.sh ui -- all` after `make build-pwa`.

## Test strategy

Run `cd web && ./node_modules/.bin/vitest run src/components/sessionControls.chrome.test.tsx src/components/VoiceInputBar.test.tsx`. Then the verify-roam UI harness with a new run id. Connected behavior is dictation: Press to speak still reacts, which the live scenario already drives. Do not edit `SessionsPanel` or the frozen Go tests.
