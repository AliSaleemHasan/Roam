# Code elevation — composer

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `web/src/components/VoiceInputBar.tsx`, `web/src/pages/SessionsPanel.tsx`, `web/src/App.tsx`, `web/src/pages/HomePage.tsx`. Callers read only for interfaces: `main.tsx` mounts `App`; `useAppSession` supplies `session`, `section`, `selectSection`, and `completePairing`; `SessionsPanel` is the only production `VoiceInputBar` caller. Tests were not edited.

## Summary
Reviewed the open-session composer against all 13 dimensions. On an open session the primary nav is unmounted (`section !== "sessions" || !conversationOpen`). The transcript frame is the `min-h-0 flex-1` wrapper around `SessionStream`. That wrapper, the message field, the Press to speak button, and the composer form have no border utility and the form has no rounded card. The field's accessible name is Message, the placeholder is `Message…`, and nothing auto-focuses it. Voice is a button named Press to speak whose only child is an `aria-hidden` microphone. Send stays in that row, named Send, with the ink tokens the row test locks. The form pads with `env(safe-area-inset-bottom)`. Focus uses `focus-visible`, the press scale is `motion-safe` only, and there is no `transition: all`. Connect, Scan, Diff, and Stop were not moved. The tab bar was not put back.

Single responsibility holds at the composer boundary. The bar owns the field, the hold, and the post. Text posts in `sendPrompt`. Audio posts in `uploadAudio`. Speech stays in `beginSpeech`. Open-closed does not bite: `supports_audio` is still a boolean, and the recording, dictation, and capture switches end in `never`. Liskov and interface segregation do not apply. There is no subtype. `VoiceInputBarProps` is `sessionId` and `model`, and both are read. Dependency inversion holds at the tested boundary. The bar calls `apiPost` and `apiPostForm`. The row test fakes `fetch` above that client. Session ids still go through `sessionInputPath`, which rejects an unsafe path id before the POST.

DRY and KISS hold for policy. The input path is not copied. `controlClass` stays local. Send's border and ink are the row contract, not an authorization rule. Names stay Message, Press to speak, Send, Sending…, Cancel, and Listening…. Cyclomatic complexity is the existing hold, epoch, empty-text, and sending guards. Shift+Enter does not `preventDefault`, so the line break stands. Plain Enter does `preventDefault` and `requestSubmit`. Error encapsulation holds. `recordingProblem` and `DictationStart` still separate discard, denial, unavailable, and failure. Abort does not surface as a send failure. `formatApiError` still fills the alert. Stop and delete still set their contract alerts and clear the busy flag in `finally`. Separation of concerns holds. Markup is in the bar. HTTP stays in the API client. The path rule stays in `pathId`. Recording stays in `voice/recorder`. `SessionsPanel` still only passes `sessionId` and `resolveVoiceModel(...)`.

No injection, unsanitized HTML, secret, new write path, or user-supplied fetch URL. The prompt is a JSON text field. The clip is a `FormData` blob with a fixed name chosen from the mime type. Notices are React text. The `Blob` `arrayBuffer` shim still defines the method only when it is missing. `Date.now()` only ticks the recording clock, which the voice tests already cover. There is no `new Client()` on the composer path and no uncached `useEffect` plus `fetch` inside these four files. The posts are user-initiated. The row is three controls plus, while recording or uploading, one clock or one Cancel. It is not an unbounded list. Socket frames still go to the virtualized `SessionStream`. Permission cards still render above the composer. A closed delete dialog is `display: none`, so the composer is the last visible region.

The open-session column still has `border-b border-border`. That class is on the parent of the transcript frame, not on the frame, the field, or the form. The composer test measures the frame. It was left in place. The dominant risk is a drive-by that puts a resting border or a rounded card back on the field or the form, restores the primary nav over the composer, auto-focuses Message, or replaces the microphone with visible Press to speak text. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [NICE-TO-HAVE] Cyclomatic complexity — composition Enter is cancelled before the guard
- File: `web/src/components/VoiceInputBar.tsx:282`
- Smell: `onPromptKeyDown` calls `preventDefault` before `isComposing` or key code 229. An IME confirm can be swallowed instead of committed. The row test only asserts that those keys do not post. Plain Enter still sends with no newline. Shift+Enter still inserts a newline and does not send.
- Change: Not applied. Returning before `preventDefault` while composing would change what the key does. This pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — the clock and Cancel share the nowrap composer row
- File: `web/src/components/VoiceInputBar.tsx:513`, `web/src/components/VoiceInputBar.tsx:561`
- Smell: The row does not wrap. While recording, the timer is a `shrink-0` sibling after Send. While uploading, Cancel is too. The textarea is `min-w-0 flex-1`, so on a narrow phone it yields width to those controls. Press to speak, Message, and Send stay in that order.
- Change: Not applied. Parking the clock and Cancel under the row would change the recording layout. Do not add `flex-wrap`. That would let the three contract controls leave one row.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — a clip can post to the session now on screen
- File: `web/src/components/VoiceInputBar.tsx:264`, `web/src/components/VoiceInputBar.tsx:302`, `web/src/pages/SessionsPanel.tsx:576`
- Smell: Text send closes over the `sessionId` from the submit render. `uploadAudio` reads `sessionIdRef.current` when the clip is ready, and that ref tracks the latest prop. `VoiceInputBar` is not keyed by session, so a switch while a recording is stopping can post the clip to the session that is open now. The draft, the alert, and the listening flag also stay on the same instance. Both sessions are the paired user's. The path id is still rejected when it is unsafe. This is not a missing authz check.
- Change: Not applied. Capturing the id at gesture start, or remounting the bar per session, would drop or retarget in-flight speech. That is a behavior change, and this pass only applies MUST-FIX.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — open-session chrome is reported after paint
- File: `web/src/pages/SessionsPanel.tsx:170`, `web/src/pages/HomePage.tsx:52`, `web/src/App.tsx:26`
- Smell: `onConversationChange(activeSession !== null)` still runs in an effect. The first paint after choosing a row still has the idle Sessions heading and the Primary nav. The effect then clears both. A section change away from Sessions still clears the flags during render. The steady state matches the contract: an open session has no primary nav, and the composer is the bottom edge.
- Change: Not applied. Calling the parent setter from `showSession` would remove that frame. That is an observable paint change, and this pass only applies MUST-FIX.
- Status: deferred

## Tests
Production files were not edited, so the composer test command was not run.

## Follow-ups
None for this gate. Do not put the primary nav back on an open session. Do not move Connect, Scan, Diff, Stop, Resume, or Switch Model. Do not put a resting border or a rounded card on the transcript frame, the message field, the Press to speak button, or the composer form. Do not auto-focus Message. Do not show the words Press to speak. Do not strip `min-h-11`, `rounded`, `border`, `bg-fg`, or `text-canvas` from Send. Leave the composition-Enter order, the in-row clock and Cancel, the live session id on upload, and the post-paint conversation flag unless a later issue asks for that behavior.
