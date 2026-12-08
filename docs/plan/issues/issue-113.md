---
id: issue-113
title: Keep the composer above the keyboard
parent: issue-110
branch: issue/issue-110
deps: [issue-112]
source_tasks: [task-004]
domain: ui
---

# issue-113: Keep the composer above the keyboard

## Intent

When the person taps the message field, the system keyboard can cover it. The field should stay on screen. The app should not invent its own keyboard, and it should not open the keyboard by itself.

## Inputs

- `web/index.html` sets `viewport-fit=cover` and does not set `interactive-widget`.
- The open column is `h-[calc(100dvh-1.5rem)]`. A dynamic viewport unit does not shrink when the keyboard overlays the page.
- The composer already pads `env(safe-area-inset-bottom)`. Enter-to-send already ignores `isComposing`.
- Issue-112 has put the field on a surface. The field is not auto-focused.

## Outputs

- The viewport meta keeps `viewport-fit=cover` and adds `interactive-widget=resizes-content`.
- A pure inset function reads the layout height and the visual viewport height. A shorter visual viewport returns the overlap. An equal or missing visual viewport returns zero. The composer padding includes the safe area and that inset.
- The conversation scroll padding clears the composer. The textarea stays. No custom keyboard.

## Sub-tasks

1. Add the viewport token and the inset function.
2. Pad the composer with the safe area plus the inset, and pad the conversation scroll.
3. Lock the inset math in a test, then run the phone UI proof for the slice.

## Acceptance criteria

- [ ] A visual viewport shorter than the layout height returns that overlap, and an equal height returns zero. Evidence: `VoiceInputBar.keyboard.test.tsx`.
- [ ] Opening a session does not focus the Message field. Evidence: `SessionsPanel.composer.test.tsx`.
- [ ] Enter still sends, and a composing Enter does not. Evidence: `VoiceInputBar.row.test.tsx`.
- [ ] The phone UI run passes, and the 390×844 conversation shot shows the Message field at the bottom of the visible page. Evidence: `control-roam.sh ui` report and PNG.

## Test strategy

Run `npm test -- src/components/VoiceInputBar.keyboard.test.tsx src/pages/SessionsPanel.composer.test.tsx src/components/VoiceInputBar.row.test.tsx` in `web/`. Then run `.agents/skills/verify-roam/scripts/control-roam.sh ui -- all` with a new `ROAM_VERIFY_RUN_ID`. Headless Chrome does not open a physical keyboard, so the inset test uses fake heights. The report's conversation screenshot is the layout proof. Connected screens in that run: the full-page menu, the resumed session, Projects, Device, and the pair page.
