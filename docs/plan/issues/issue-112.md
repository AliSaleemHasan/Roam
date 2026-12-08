---
id: issue-112
title: Separate the message field from the page
parent: issue-110
branch: issue/issue-110
deps: [issue-111]
source_tasks: [task-003]
domain: ui
---

# issue-112: Separate the message field from the page

## Intent

The message field is transparent on the canvas, so it does not look like a place to type. It should use the existing surface and a hairline. The microphone and Send stay as they are.

## Inputs

- `VoiceInputBar` labels the field Message, placeholder `Message…`, and leaves it `bg-transparent` with no border.
- The microphone is a 20px icon, accessible name Press to speak, hit target at least 44px, with no visible text.
- Send is ink (`bg-fg`, `text-canvas`). `SessionsPanel.composer.test.tsx` requires the field, the voice control, and the form to have no border utility.

## Outputs

- The field and the microphone sit in one surface with `bg-surface` and `border-border`, using the existing `rounded` radius. Send stays outside that surface and stays ink.
- The transcript wrapper stays unframed. No new color, pill, or gradient.
- The quiet-screen borderless assertion is replaced by this surface.

## Sub-tasks

1. Paint the field and the microphone as one surface with a hairline.
2. Keep Send ink and the microphone icon-only.
3. Point the composer test at the surface and the hairline.

## Acceptance criteria

- [ ] The Message field's box uses the surface fill and a hairline, and the transcript has no frame. Evidence: `SessionsPanel.composer.test.tsx`.
- [ ] Press to speak is still a button whose only graphic is the microphone, with no visible text and a 44px target. Evidence: the same test.
- [ ] Send still has the ink classes, and the order is microphone, Message, Send. Evidence: `VoiceInputBar.row.test.tsx`.
- [ ] The field is not focused when a session opens. Evidence: the composer test.

## Test strategy

Run `npm test -- src/pages/SessionsPanel.composer.test.tsx src/components/VoiceInputBar.row.test.tsx` in `web/`. The borderless field assertion changes because the field must separate from the page. Proof is the Vitest output. The phone shot of the field is part of the UI run on issue-113.
