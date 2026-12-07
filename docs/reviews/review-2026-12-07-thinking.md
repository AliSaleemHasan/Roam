# Code elevation — thinking progress

- Date: 2026-12-07
- Mode: auto-apply
- Scope: production diff `19e6571da5b5c56c9831a4a615be80bcdc5cc80c..b91fd7c017372d5528880d908e214efee8467153` in `web/src/components/SessionStream.tsx` and the `status` prop passed from `web/src/pages/SessionsPanel.tsx`. Callers only to judge that prop and the thinking mark. Tests, `wsClient.ts`, `statusLabel`, and `displayedStatus` were not edited.

## Summary
Reviewed the quiet Thinking mark against all 13 dimensions. `SessionStream` takes an optional `status`. While it is `running` and the last assistant chunk is missing, the mark renders on that pass. A new assistant id hides it on that pass, because `armedMark` still names the previous id. The effect then clears any pending timer, stores the new id, and starts a 400ms `window.setTimeout`. When the timer fires, the mark returns only if that same id is still the last assistant chunk. Leaving `running` hides the mark on that pass. The cleanup clears the timer when `status` or the id changes. Terminal chunks and `event.error` do not move the id. `SessionsPanel` passes `displayedStatus(activeSession)` and already keys the stream by session id, so the timer state does not leak across sessions. Omitting `status` does not show the mark.

Single responsibility holds. `ThinkingMark` only paints the native progress and the sibling word. The effect only arms the quiet flag. `showThinking` is the render gate. `sessionDisplayRows` is unchanged and still only groups the stream. One caller owns each helper, so they stay in this file. Open-closed does not bite: `SessionStatus` is the closed union from `SessionList`, and this file checks `running` rather than copying the five status words. Liskov and interface segregation do not apply. There is no subtype, and `status` is read. `sendFrame` is still only passed on the terminal path. Dependency inversion holds. The file imports the `SessionStatus` type and does not construct a client. The thinking, assistant, and terminal tests render `SessionStream`.

DRY and KISS hold for policy. `assistantMark` and `sessionDisplayRows` both walk events, but one returns the last assistant id and the other returns joined rows. `statusLabel("running")` stays "Thinking" on the list and the header even while a fresh chunk hides this mark. `ESTIMATED_ROW_PX` and `THINKING_BAND_PX` are both 48 and are not the same rule: one estimates a row, the other reserves end padding. Names match the behavior. `mark` is the last assistant event id, which is a monotonic stored id, not a clock. Cyclomatic complexity is the early returns in the effect plus one boolean gate. Nothing is caught or swallowed. Error encapsulation holds: `event.error` is still `role="alert"` with `text-danger`, `bg-danger-bg`, and `border-danger-border`. Separation of concerns holds. The socket stays in `wsClient`. The permission card stays on the panel. The mark is outside the "Session stream" list and, when `pty` or any terminal chunk is set, outside `TerminalView`.

No injection, secret, new write path, or unsanitized HTML. Event text is still a text node. The progress name and the visible word are the literal `Thinking`. The word is a sibling span, not a child of `<progress>`, and the progress has no `aria-live` and no `animate` class. `value={1}` and `max={1}` keep the control determinate so the user agent does not play an indeterminate animation. The webkit and Mozilla selectors paint that full value as a 1px `currentColor` rule. In the terminal branch, `h-auto!` overrides `TerminalView`'s `h-full` so `flex-1` leaves room for the mark inside the fixed height. Those are the ink rule and the footer slot the issue asks for, not a second theme.

Testability holds. The 400ms branch is the fake-timer test. There is no `Date.now()` and no `new Client()`. The list stays virtualized (`anchorTo: "end"`, `followOnAppend: true`, `measureElement`). The mark is one node, not an unbounded map. `assistantMark` is a pass over events already in memory, not a fetch. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] KISS — quiet band is not scrolled into view
- File: `web/src/components/SessionStream.tsx:193`, `web/src/components/SessionStream.tsx:223`
- Smell: The structured mark is `absolute` at the bottom of the virtualizer sizer, and `paddingEnd` grows by `THINKING_BAND_PX` when it appears. `followOnAppend` runs only when the last item key changes. A padding-only growth leaves `scrollTop` where it was, so a reader already at the end is one band short of the word. The band is also a fixed 48px while the mark's padding and type are `rem`, so large text can overlap the last row. The terminal branch does not have this gap: the mark is a flex sibling.
- Change: Not applied. Pulling the band into view would write `scrollTop` next to the virtualizer's own end anchor, and the frozen thinking test only requires the progress to be in the document. The `h-auto!` terminal slot and the progress pseudo-element selectors stay; they are the layout that keeps the mark outside `TerminalView` and stops the native animation.
- Status: deferred

## Tests
Production files were not edited.

`cd web && npx vitest run src/components/SessionStream.thinking.test.tsx src/components/SessionStream.assistant.test.tsx src/components/SessionStream.terminal.test.tsx`

```
✓ src/components/SessionStream.assistant.test.tsx (1 test) 95ms
✓ src/components/SessionStream.thinking.test.tsx (4 tests) 147ms
✓ src/components/SessionStream.terminal.test.tsx (2 tests) 253ms

 Test Files  3 passed (3)
      Tests  7 passed (7)
```

xterm logged jsdom's unimplemented `HTMLCanvasElement.prototype.getContext` during the terminal test. Both terminal tests passed.

`cd web && npx tsc -p tsconfig.json --noEmit` exited 0.

`python3 ~/.llms/skills/orchestrate-flow/scripts/frozen_tests.py --issues-dir /home/ash/ash/code/roam/docs/plan/issues --id issue-097 --root . check`

```
{
  "ok": true,
  "changes": []
}
```

No test file was modified.

## Follow-ups
None that need a plan. Do not extract `ThinkingMark`, `assistantMark`, the quiet timer, or the display-row helpers. Do not restyle the `event.error` wash. Do not move `statusLabel` or `displayedStatus`. Do not merge the token files or extract a shared button class. Do not add a websocket event or edit `wsClient.ts`. Do not drop `h-auto!` or the progress bar's `::-webkit-progress-bar`, `::-webkit-progress-value`, or `::-moz-progress-bar` selectors. Do not put the word Thinking in an `aria-live` region.
