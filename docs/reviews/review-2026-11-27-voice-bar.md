# Code elevation — voice input bar

- Date: 2026-11-27
- Mode: auto-apply
- Scope: `web/src/components/VoiceInputBar.tsx`, `web/src/voice/recorder.ts`, `web/src/api/client.ts`

## Summary
Reviewed the press-to-speak bar, the `MediaRecorder` / `SpeechRecognition` adapter, and the shared fetch client against all 13 dimensions. LSP and ISP do not apply: there is no subtype hierarchy and no fat interface with dummy methods. Open-closed does not apply: `supports_audio` is a boolean branch, not a switch over an existing variant interface. Session ids still go through `rejectUnsafePathId` before they are interpolated, audio is posted only to `POST /api/v1/sessions/:id/input`, denial copy stays `Microphone permission denied`, and the composer stays enabled. Status and transcripts are rendered as text. Colors and type use theme utilities only. There is no `any` and no `as` cast (the `PointerEvent as PressEvent` import is a rename). Screen data is not loaded with `useEffect` + `fetch`; the posts are user-initiated mutations. The dominant defect was a single `holding` flag that treated pointer cancel and unmount as a short-press send, plus a recorder result that collapsed failure into the same `null` as an intentional discard.

## Counts
- MUST-FIX found / applied: 2 / 2
- NICE-TO-HAVE found / applied: 5 / 0

## Findings

### [MUST-FIX] Error encapsulation — cancel and unmount uploaded an armed clip
- File: `web/src/components/VoiceInputBar.tsx:396`
- Smell: `beginAudio` treated `holding === false` as "the user released, send the clip." Pointer cancel and unmount cleared that flag before `getUserMedia` resolved and did not yet have a capture to discard, so the microphone still opened and the clip was posted. A real early `pointerup` is a different outcome and must still upload.
- Change: `releaseHold` bumps a hold epoch and discards any live capture. Cancel and unmount call it. An in-flight `getUserMedia` whose epoch moved is discarded and not uploaded. An early release leaves the epoch alone, stops, and still uploads. The public props are unchanged. Denial still sets the same message and leaves the composer enabled.
- Status: applied (`94c85c3d1b92e21ddbc6f180cc2cc30bff5597ce`)

### [MUST-FIX] Error encapsulation — recorder failure was indistinguishable from discard
- File: `web/src/voice/recorder.ts:118`
- Smell: `stop()` resolved `CapturedAudio | null`. Discard, an empty take, the 15 MB cap, and a `MediaRecorder` `error` event all became `null`, and the bar returned without a message. Callers could not tell a cancelled take from a failed one.
- Change: `stop()` resolves a `RecordingStop` union: `captured`, `discarded`, `empty`, `over-cap`, or `failed`. Only `captured` is uploaded. Over-cap shows `Recording exceeds the 15 MB limit.` Failed shows `Could not record audio.` Discard and empty stay quiet. `ActiveRecording.discard()` still resolves `discarded` and does not reject, so a cancel cannot surface as an unhandled rejection.
- Status: applied (`73475cc1ea7059a7c979914dfd865ab7472d2d00`)

### [NICE-TO-HAVE] KISS — building the upload form patches `Blob.prototype`
- File: `web/src/components/VoiceInputBar.tsx:183`
- Smell: `audioForm` calls `ensureBlobArrayBuffer`, which defines `Blob.prototype.arrayBuffer` when it is missing. This runtime already has `Blob.prototype.arrayBuffer`, so the patch does not run on the tested path. The upload itself does not read the bytes.
- Change: Not applied. Read bytes at the call site that needs them instead of patching the prototype.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — non-denial speech errors are ignored
- File: `web/src/voice/recorder.ts:337`
- Smell: `onerror` reports `not-allowed` and `service-not-allowed` only. `aborted` and `no-speech` must stay quiet, because cancel and silence are not failures. `network` and `audio-capture` also produce no transcript and no message. The composer stays usable.
- Change: Not applied. Add a failure callback for the codes that are neither denial nor benign, without a speech SDK.
- Status: deferred

### [NICE-TO-HAVE] Cyclomatic complexity — a failed pointer capture is discarded
- File: `web/src/components/VoiceInputBar.tsx:207`
- Smell: `holdPointer` swallows a missing or throwing `setPointerCapture`. The press still starts. If the pointer is then released outside the button, `pointerup` may not reach it, so a live microphone is not stopped until unmount. Browsers that capture the pointer on `pointerdown` do not hit this path. The unit tests fire `pointerup` on the button.
- Change: Not applied. Also end the gesture on `lostpointercapture`. Do not add a dependency.
- Status: deferred

### [NICE-TO-HAVE] KISS — `stop()` leaves a gap before the upload is marked busy
- File: `web/src/components/VoiceInputBar.tsx:410`
- Smell: `beginPress` returns early when a capture or an `AbortController` exists. Between `recording.stop()` and `uploadAudio` setting `abortRef`, both are empty, so a second press can open the microphone while the first take is still stopping. The tested path is one press, then release, then cancel of that single upload.
- Change: Not applied. Hold the epoch as busy until the take is uploaded or dropped.
- Status: deferred

### [NICE-TO-HAVE] Dependency inversion — the bar calls the concrete fetch helpers
- File: `web/src/components/VoiceInputBar.tsx:13`
- Smell: The component imports `apiPost` and `apiPostForm`. The unit tests already fake `globalThis.fetch`, `MediaRecorder`, and `SpeechRecognition`, so the branching is testable without a port. `generateUuidV4` in `client.ts` uses `crypto.randomUUID` and falls back to `Math.random` only when Web Crypto is missing; that fallback is an idempotency token, not a credential, and the tested path uses `crypto.randomUUID`.
- Change: Not applied. Injecting a poster would only add a seam.
- Status: deferred

## Tests
`cd web && npm test && npm run typecheck` after each production edit.

Last run: Vitest `Test Files  9 passed (9)`, `Tests  21 passed (21)`; `tsc --noEmit` exited 0.

Throwaway checks (not committed) also showed: pointer cancel and unmount during `getUserMedia` do not call `fetch`, while an early `pointerup` still uploads; a recorder `error` shows `Could not record audio.` and does not upload; a chunk past 15 MB shows `Recording exceeds the 15 MB limit.` and does not upload.

## Follow-ups
The issue text also names a skill quick-picker chip. It is not part of these three files and is a feature gap, not a SOLID or security defect.

`VoiceInputBar` stays unmounted in `App.tsx`. No speech SDK and no new dependency were added.
