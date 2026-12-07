# Code elevation — responding mark

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/components/SessionStream.tsx`, `web/src/components/SessionStream.css`, and the `status` prop passed from `web/src/pages/SessionsPanel.tsx`. Callers only to judge that prop and the mark. `statusLabel`, `displayedStatus`, `wsClient.ts`, and tests were not edited.

## Summary
Reviewed the in-flight Responding mark against all 13 dimensions. `responseTurn` walks events already in memory. An `event.input` sets `inputId` and clears `settleId`. A later assistant chunk or any event with `stream: "terminal"` sets `settleId` to that event id. No input leaves both null. `showResponding` is true only when `status` is `running`, an input id exists, and the latest settle id is missing or is not the id the 400ms timer has already stored. The effect starts `window.setTimeout` only in that running-and-settled case. Its cleanup clears that timer when `status`, `inputId`, or `settleId` changes, which covers a new input, a new chunk, and a status change. Leaving `running` hides the mark on that render because the gate reads `status` directly. `SessionsPanel` passes `displayedStatus(activeSession)` and keys the stream by session id, so the timer state does not leak across sessions. Omitting `status` does not show the mark.

`ResponseMark` paints a determinate `<progress aria-label="Responding" value={1} max={1}>` and a sibling span whose text is Responding. The word is not a child of the progress element, and the progress has no `aria-live` and no `animate` token. `allowsMotion` adds `response-pulse` only when `matchMedia("(prefers-reduced-motion: no-preference)")` matches. The stylesheet applies `response-pulse` as one 2s opacity cycle, and only inside that same media query, so a missing `matchMedia` cannot start a JavaScript loop and a `reduce` preference stays static. The cycle is one fade per two seconds, under three flashes per second. `statusLabel("running")` is still `"Thinking"` on the list and the header.

Single responsibility holds. `responseTurn` only names the open turn. The effect only arms the quiet id. `showResponding` is the render gate. `ResponseMark` only paints the mark. `sessionDisplayRows` is unchanged and still only groups the stream. One caller owns each helper, so they stay in this file. Open-closed does not bite: `SessionStatus` is the closed union from `SessionList`, and this file checks `running` rather than copying the five status words. Liskov and interface segregation do not apply. There is no subtype, and `status` is read. `sendFrame` is still only passed on the terminal path. Dependency inversion holds. The file imports the `SessionStatus` type and does not construct a client. The thinking, assistant, terminal, list, and panel-status tests render the production components.

DRY and KISS hold for policy. `isTerminalChunk` is the same predicate `terminalChunks` already used, and `isSettleChunk` adds the assistant chunk on top of it. `responseTurn` and `sessionDisplayRows` both walk events, but one returns the open turn and the other returns joined rows. Names for the turn and the mark match the behavior. Cyclomatic complexity is the early return in the effect plus one boolean gate. Nothing is caught or swallowed. Error encapsulation holds: `event.error` is still `role="alert"` with `text-danger`, `bg-danger-bg`, and `border-danger-border`. Separation of concerns holds. The socket stays in `wsClient`. The permission card stays on the panel. The mark is outside the "Session stream" list and, when `pty` or any terminal chunk is set, a flex sibling after `TerminalView`. `h-auto!` still overrides `TerminalView`'s `h-full` so the mark is not inside the terminal region.

No injection, secret, new write path, or unsanitized HTML. Event text is still a text node. The progress name and the visible word are the literal `Responding`. The webkit and Mozilla selectors still paint the full determinate value as a 1px `currentColor` rule so the user agent does not play an indeterminate animation.

Testability holds. The 400ms branch is the fake-timer test. There is no `Date.now()` and no `new Client()`. The reduced-motion branch is the `matchMedia` stub in that same test. The list stays virtualized (`anchorTo: "end"`, `followOnAppend: true`, `measureElement`). The mark is one node, not an unbounded map. `responseTurn` is not a fetch. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Naming — band constant still says Thinking
- File: `web/src/components/SessionStream.tsx:22`
- Smell: `THINKING_BAND_PX` is the end padding reserved for the Responding mark. The visible word and the progress name are Responding. The old name can be read as if this mark were still the list status word.
- Change: Not applied. Renaming the constant does not change the gate, the 400ms timer, or the frozen tests, and this pass does not apply nice-to-haves.
- Status: deferred

### [NICE-TO-HAVE] KISS — quiet band is not scrolled into view
- File: `web/src/components/SessionStream.tsx:223`, `web/src/components/SessionStream.tsx:253`
- Smell: The structured mark is `absolute` at the bottom of the virtualizer sizer, and `paddingEnd` grows by `THINKING_BAND_PX` when it appears. `followOnAppend` runs when the last item key changes, and that path scrolls to the new total size, so an `event.input` that reveals the mark does bring the band along. A status-only reveal does not change the last key, so `scrollTop` stays and a reader already at the end is one band short of the word. The band is also a fixed 48px while the mark's padding and type are `rem`. At a 16px root the mark is about 2.25rem plus 1px and fits. A root font above about 21px can overlap the last row. The terminal branch does not have this gap: the mark is a flex sibling.
- Change: Not applied. Pulling the band into view would write `scrollTop` next to the virtualizer's own end anchor, and the frozen thinking test only requires the progress to be in the document. The `h-auto!` terminal slot and the progress pseudo-element selectors stay. They keep the mark outside `TerminalView` and stop the native indeterminate animation.
- Status: deferred

## Tests
Production files were not edited.

`cd web && ./node_modules/.bin/vitest run src/components/SessionStream.thinking.test.tsx src/components/SessionList.test.tsx src/pages/SessionsPanel.status.test.tsx src/components/SessionStream.assistant.test.tsx src/components/SessionStream.terminal.test.tsx`

```
✓ src/components/SessionStream.assistant.test.tsx (1 test) 111ms
✓ src/components/SessionList.test.tsx (1 test) 253ms
✓ src/components/SessionStream.terminal.test.tsx (2 tests) 294ms
✓ src/components/SessionStream.thinking.test.tsx (5 tests) 283ms
✓ src/pages/SessionsPanel.status.test.tsx (1 test) 210ms

 Test Files  5 passed (5)
      Tests  10 passed (10)
```

xterm logged jsdom's unimplemented `HTMLCanvasElement.prototype.getContext` during the terminal test. Both terminal tests passed.

`python3 ~/.llms/skills/orchestrate-flow/scripts/frozen_tests.py --issues-dir /home/ash/ash/code/roam/docs/plan/issues --id issue-100 --root . check`

```
{
  "ok": true,
  "changes": []
}
```

No test file was modified.

## Follow-ups
None that need a plan. Do not extract `ResponseMark`, `responseTurn`, `allowsMotion`, or the quiet timer. Do not restyle the `event.error` wash. Do not move `statusLabel` or `displayedStatus`, and do not change the running word away from Thinking. Do not put the word Responding inside the progress element or in an `aria-live` region. Do not add an `animate` token to the progress element. Do not drive the pulse with a JavaScript timer. Do not drop the `prefers-reduced-motion: no-preference` gate. Do not drop `h-auto!` or the progress bar's `::-webkit-progress-bar`, `::-webkit-progress-value`, or `::-moz-progress-bar` selectors. Do not add a websocket event or edit `wsClient.ts`.
