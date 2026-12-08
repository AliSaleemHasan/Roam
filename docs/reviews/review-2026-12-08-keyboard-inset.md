# Code elevation — keyboard inset

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/components/keyboardInset.ts`, the form padding in `web/src/components/VoiceInputBar.tsx`, `scrollPaddingBottom` in `web/src/components/SessionStream.tsx`, and the viewport meta in `web/index.html`. Callers were read only for layout: `SessionsPanel` mounts the stream and the bar; `HomePage` sizes the open column. `VoiceInputBar.keyboard.test.tsx` was read. Tests were not edited. Recording, dictation, the terminal, and the message surface were not refactored.

## Summary

Reviewed the issue-113 inset against all 13 dimensions. `keyboardOverlap` is a pure function of layout height and visual height. A shorter visual height returns the difference. An equal, taller, or missing visual height returns zero. `useKeyboardOverlap` starts at zero, measures `window.innerHeight` and `window.visualViewport?.height` from an effect, and listens for `resize` on `window` and, when present at mount, on that visual viewport. The composer padding is `calc(env(safe-area-inset-bottom) + ${overlap}px)`. The structured transcript sets `scrollPaddingBottom` to that same overlap. `web/index.html` keeps `viewport-fit=cover` and adds `interactive-widget=resizes-content`. There is no custom keyboard, no auto-focus, and no session URL.

Single responsibility holds. The pure function only does the subtraction. The hook only subscribes and stores the number. The bar and the stream only apply it as padding. Open-closed, Liskov, and interface segregation do not apply. There is no variant switch, subtype, or new prop. `VoiceInputBarProps` is still `sessionId` and `model`. Dependency inversion holds at the tested boundary. The branching policy does not import a viewport SDK. The hook is the only reader of `window`, and the unit test calls `keyboardOverlap` with fake heights.

DRY and KISS hold for the policy. The overlap formula is not copied into the bar or the stream. Both call `useKeyboardOverlap`. That is two listeners for one measurement. The hook is already the shared function. A context for one number would not remove a defect. Names match the work: `keyboardOverlap`, `useKeyboardOverlap`, and `overlap`. Cyclomatic complexity is the one guard in the pure function plus the null check before adding and removing the visual-viewport listener. No path is unreachable and no error is swallowed. A missing visual viewport takes the undefined height and returns zero, which is the plan's failure behavior. Error encapsulation does not apply. This change has no thrown error and no HTTP status.

Separation of concerns holds. The meta token is in `index.html`. The math is in `keyboardInset.ts`. Markup stays in the bar and the stream. The open column is `h-[calc(100dvh-1.5rem)]` inside `main`'s `pt-6`, so the column plus that padding is one dynamic viewport. The stream wrapper is `min-h-0 flex-1` and the bar is the next sibling. Extra composer padding comes out of the stream. Where the browser honors `resizes-content`, layout height and visual height shrink together, the pure function returns zero, and the column itself shortens. Where the token is ignored, only the visual height shrinks and the padding is the difference. Those two paths do not stack.

No injection, unsanitized HTML, secret, new write path, or user-supplied URL. `overlap` is a non-negative number from viewport geometry. It is interpolated as a pixel length, not as HTML. The prompt is still a controlled textarea. Testability holds for the branch the issue locked. `VoiceInputBar.keyboard.test.tsx` covers shorter, equal, taller, and missing. The hook's `window` read is the integration edge the plan left to a phone, not a hidden client with no test of the policy. There is no `Date.now()`, `new Client()`, or `useEffect` plus `fetch` on this path. The structured stream stays virtualized. The overlap does not map an unbounded list.

`scrollPaddingBottom` is CSS scroll padding. TanStack Virtual does not read it. Its `scrollPaddingEnd` option stays at the default of zero, and `anchorTo: "end"` uses the scrollport size. CSS scroll-padding does not change that size. The clearance is the flex shrink from the composer padding. Passing the overlap as `scrollPaddingEnd` would add a second gap inside the already shorter scrollport. The pty branch does not set scroll padding. `TerminalView` already fits from a `ResizeObserver` when that column shrinks. The terminal was left alone.

The dominant risk is a later change that drops `viewport-fit=cover`, replaces the system keyboard, auto-focuses Message, or adds the overlap again on the virtualizer. That was not done. No MUST-FIX.

## Counts

- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] KISS — visualViewport uses != null

- File: `web/src/components/keyboardInset.ts:26`
- Smell: The add and remove paths use `viewport != null`. The rest of `web/src` writes `!== null`. `window.visualViewport` is `VisualViewport | null`, so the two checks accept the same value. A missing viewport still passes `undefined` into `keyboardOverlap` and returns zero. The loose check does not hide a side effect.
- Change: Not applied. Rewriting it to `!== null` would not change behavior. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the inset ignores visualViewport.offsetTop

- File: `web/src/components/keyboardInset.ts:19`
- Smell: The hook passes only `visualViewport.height`. When the visual viewport is panned, the obscured bottom of the layout viewport is `innerHeight - height - offsetTop`. The hook listens for `resize` and not `scroll`, which is the event that reports an offset change without a height change. Where `interactive-widget=resizes-content` is honored, `innerHeight` and `visualViewport.height` match and the pure function returns zero, so this does not add a second pad. The issue locks the function to layout height and visual height. The keyboard test locks shorter, equal, taller, and missing.
- Change: Not applied. Subtracting `offsetTop` in the hook would change the inset on a panned viewport. Do not add an offset argument to `keyboardOverlap`. This pass only applies MUST-FIX.
- Status: deferred

## Tests

Production code was not edited, so the keyboard test command was not run.

## Follow-ups

None for this gate. Do not drop `viewport-fit=cover` or `interactive-widget=resizes-content`. Do not change `keyboardOverlap` to take `offsetTop`. Do not pass the overlap as the virtualizer `scrollPaddingEnd`. Do not add a custom keyboard, a rail, or a session URL. Do not auto-focus Message. Leave recording, dictation, the terminal, and the message surface as they are.
