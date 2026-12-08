# Code elevation — message surface

- Date: 2026-12-08
- Mode: auto-apply
- Scope: the issue-112 surface in `web/src/components/VoiceInputBar.tsx` (commit `12febef`). The change is the `rounded border border-border bg-surface` wrapper around Press to speak and the Message textarea, and the removal of `bg-canvas` from that microphone button. Read for the mount only: `SessionsPanel` is the production caller. The surface, row, and composer tests were read and run. They were not edited. Recording, dictation, upload, and `SessionsPanel` were not refactored.

## Summary

Reviewed that wrapper against all 13 dimensions. Press to speak and Message sit in one flex box with the existing surface fill and hairline. Send stays a sibling of that box and stays ink (`border border-fg bg-fg text-canvas`). The textarea stays `bg-transparent` with no border utility. The microphone stays a button named Press to speak whose only child is an `aria-hidden` icon, with `min-h-11` and `min-w-11`. Dropping `bg-canvas` keeps that button from painting a chip on the shared fill. The form has no border utility and no rounded card. The transcript frame and the session stream are not inside the hairline. Opening a session does not focus Message.

Single responsibility holds for this change. The wrapper is presentational. It has no handler, no request, and no second label. The label still points at the textarea with `htmlFor`. Open-closed, Liskov, and interface segregation do not apply. There is no new variant, subtype, or prop. `VoiceInputBarProps` is still `sessionId` and `model`. Dependency inversion is unchanged. The bar still posts through `apiPost` and `apiPostForm`. The new node does not construct a client.

DRY and KISS hold. The classes are the site tokens, not a new color, pill, or gradient. `--color-surface` and `--color-canvas` both resolve to `--ground`. The hairline is what separates the field from the page, which is the approved token choice. A component for this one caller would hide nothing and was not added. Names stay Message, Press to speak, and Send. The wrapper adds no branch, so cyclomatic complexity is unchanged. No path is unreachable and no error is swallowed. Error encapsulation is unchanged. Denial, failure, and dictation notices stay text under the form, outside the surface.

Separation of concerns holds. The surface is one div in the bar. HTTP stays in the API client. Recording stays in `voice/recorder`. `SessionsPanel` still only passes `sessionId` and `resolveVoiceModel(...)`. The recording clock and Cancel stay siblings of the surface, as they were siblings of the field. They were not moved.

No injection, unsanitized HTML, secret, new write path, or user-supplied URL. The class string is static. The prompt is still a controlled textarea value. Notices are still React text. Testability holds. The surface test takes the smallest ancestor of the microphone that also holds Message and does not hold Send, and requires `bg-surface`, `border-border`, and `rounded`. The row test still requires microphone, Message, then Send, with Send ink. The composer test still requires no border utility on the field, the voice button, the transcript frame, or the form. There is no new `Date.now()`, `new Client()`, or `useEffect` plus `fetch`. The extra node is one flex item, not an unbounded list.

The dominant risk is a later change that puts the hairline on the textarea, the form, or the transcript, pulls Send inside the surface, or paints the microphone with a second fill. That was not done. No MUST-FIX.

## Counts

- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings

None.

## Tests

Production code was not edited. From `web/`:

`npx vitest run src/pages/SessionsPanel.surface.test.tsx src/components/VoiceInputBar.row.test.tsx src/pages/SessionsPanel.composer.test.tsx`

3 files, 4 tests, passed.

## Follow-ups

None for this gate. Do not put a border on the textarea, the form, or the transcript. Do not restyle Send. Do not put Send inside the surface. Leave the surface on `bg-surface`, `border-border`, and `rounded`.
