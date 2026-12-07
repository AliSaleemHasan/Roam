# Code elevation — composer row

- Date: 2026-12-07
- Mode: auto-apply
- Scope: `web/src/components/VoiceInputBar.tsx` and its direct production caller `web/src/pages/SessionsPanel.tsx` (read only; not edited). Tests were not edited.

## Summary
Reviewed the one-row composer against all 13 dimensions. Press to speak, the Prompt textarea, and Send sit in that order in one `flex` row (`items-end`, no `flex-col`). The textarea is `min-w-0 flex-1`, grows through `fitComposer` until `max-h-40`, then scrolls. Send keeps `min-h-11`, `rounded`, `border`, `bg-fg`, and `text-canvas`. Press to speak stays a quiet control: `border-border`, `bg-canvas`, `text-fg`, and no `bg-danger-bg` or `text-danger`. No new color or font. `SessionsPanel` still only passes `sessionId` and `resolveVoiceModel(...)`.

Single responsibility holds. The bar owns the composer and the press-to-speak hold. Text posts in `sendPrompt`. Audio posts in `uploadAudio`. Speech stays in `beginSpeech`. Open-closed does not bite: `supports_audio` is still a boolean, and the recording, dictation, and capture switches end in `never`. Liskov and interface segregation do not apply. There is no subtype. `VoiceInputBarProps` is `sessionId` and `model`, and both are read. Dependency inversion holds at the tested boundary. The bar calls `apiPost` and `apiPostForm`. The row test and the chrome test fake `fetch` above that client. Session ids still go through `sessionInputPath`, which rejects an unsafe path id before the POST.

DRY and KISS hold for policy. The input path is not copied. `controlClass` stays local. The ink and quiet utilities are the tokens the chrome test locks, not an authorization rule. Names stay Prompt, Press to speak, Send, Sending…, Cancel, and Listening…. Cyclomatic complexity is the existing hold, epoch, empty-text, and sending guards. A composing Enter or key code 229 does not post. Shift+Enter does not `preventDefault`, so the line break stands. Plain Enter does `preventDefault` and `requestSubmit`, so the prompt posts without a second newline. Error encapsulation holds. `recordingProblem` and `DictationStart` still separate discard, denial, unavailable, and failure. Abort does not surface as a send failure. `formatApiError` still fills the alert. Separation of concerns holds. Markup is in the bar, HTTP stays in the API client, the path rule stays in `pathId`, and recording stays in `voice/recorder`. `SessionsPanel` was not edited.

No injection, unsanitized HTML, secret, new write path, or user-supplied fetch URL. The prompt is a JSON text field. The clip is a `FormData` blob with a fixed name chosen from the mime type. Notices are React text. The `Blob` `arrayBuffer` shim still defines the method only when it is missing, and this runtime already has it. `Date.now()` only ticks the recording clock, which the voice tests already cover. There is no `new Client()` and no uncached `useEffect` plus `fetch`. The posts are user-initiated. The row is three controls plus, while recording or uploading, one clock or one Cancel. It is not an unbounded list.

The dominant risk is a drive-by that stacks the field again, wraps the row, strips an ink token, puts a danger wash on Press to speak, or lets plain Enter insert a newline. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Cyclomatic complexity — composition Enter is cancelled before the guard
- File: `web/src/components/VoiceInputBar.tsx:283`
- Smell: `onPromptKeyDown` calls `preventDefault` before `isComposing` or key code 229. An IME confirm can be swallowed instead of committed. The row test only asserts that those keys do not post. Plain Enter still sends with no newline. Shift+Enter still inserts a newline and does not send.
- Change: Not applied. Returning before `preventDefault` while composing would change what the key does. This pass only applies behavior-preserving MUST-FIX, and this one would touch the composer key contract.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the clock and Cancel share the nowrap composer row
- File: `web/src/components/VoiceInputBar.tsx:513`, `web/src/components/VoiceInputBar.tsx:544`
- Smell: The row no longer wraps. While recording, the timer is a `shrink-0` sibling after Send. While uploading, Cancel is too. The textarea is `min-w-0`, so on a narrow phone it yields width to those controls. The three contract controls stay in order. The row test ignores any other child.
- Change: Not applied. Parking the clock and Cancel under the row would change the recording layout. Do not add `flex-wrap`. That would let Press to speak, Prompt, and Send leave one row.
- Status: deferred

## Tests
Production files were not edited.

`cd web && ./node_modules/.bin/vitest run src/components/VoiceInputBar.row.test.tsx src/components/sessionControls.chrome.test.tsx`

```
✓ src/components/VoiceInputBar.row.test.tsx (2 tests) 127ms
✓ src/components/sessionControls.chrome.test.tsx (4 tests) 165ms

 Test Files  2 passed (2)
      Tests  6 passed (6)
```

No test file was modified. The full `web` suite was not re-run.

## Follow-ups
None. Do not put the textarea back above the buttons. Do not add `flex-wrap` or `flex-col` to the shared row. Do not strip `min-h-11`, `rounded`, `border`, `bg-fg`, or `text-canvas` from Send, and do not put `bg-danger-bg` or `text-danger` on Press to speak. Do not add a color or a font. Do not edit `SessionsPanel`. Leave the composition-Enter order and the in-row clock and Cancel unless a later issue asks for that behavior.
