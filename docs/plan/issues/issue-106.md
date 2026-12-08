---
id: issue-106
title: Pin a borderless composer under the transcript
parent: issue-105
branch: issue/issue-105
deps: [issue-105]
source_tasks: [task-002]
domain: ui
---

# issue-106: Pin a borderless composer under the transcript

## Intent

The transcript and the composer are boxed. On an open session the transcript fills the screen, and the composer is the bottom edge: no resting border, no pill, and no second row.

## Inputs

- `VoiceInputBar` wraps the field in `rounded-xl border` and draws a border on the textarea.
- `SessionsPanel` wraps `SessionStream` in `border border-border`.
- Issue-105 has already removed the bottom tab bar while a session is open.

## Outputs

- The transcript wrapper and the composer have no resting border and no rounded card.
- The composer is the last region in the open session and the main control on the page. The message field takes the remaining width. The row uses `env(safe-area-inset-bottom)`.
- The field has a visually hidden label Message and the placeholder `Message…`. It is not auto-focused.
- Voice is a small microphone icon, the same kind of mark WhatsApp and Telegram put beside the field. The button's accessible name stays Press to speak. The icon is `aria-hidden`. There is no visible "Press to speak" text and no resting border. The hit target stays at least 44px.
- Send stays in that row, named Send. Keyboard focus still draws the outline. Reduced motion still drops the press scale.

## Sub-tasks

1. Remove the resting border and radius from the composer and the transcript frame.
2. Pin the row to the bottom safe area and add the hidden label.
3. Update the row test so send and press-to-speak still post, and the field has no border class.

## Acceptance criteria

- [ ] The open-session transcript wrapper and the message field have no border class. Evidence: a Sessions panel Vitest and the voice row test.
- [ ] The field's accessible name is Message, it takes the remaining width, and it is not the document's active element on open. The voice control is a button named Press to speak whose only visible content is a microphone icon. Evidence: the row test.
- [ ] Send and press-to-speak still post to `/api/v1/sessions/{id}/input`. Evidence: the existing row test.
- [ ] The Thinking mark still comes from the stream, and permission cards still render above the composer. Evidence: the existing stream and permission tests.

## Test strategy

Run `npm test -- src/components/VoiceInputBar.row.test.tsx src/pages/SessionsPanel.controls.test.tsx src/components/SessionStream.thinking.test.tsx` in `web/`. Review the composer against the vendored guidelines: label, focus-visible, no auto-focus, safe area, no `transition: all`. Proof is the Vitest output.
