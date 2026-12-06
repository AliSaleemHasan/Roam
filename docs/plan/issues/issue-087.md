---
id: issue-087
title: Polish VoiceInputBar send feedback and speech dictation UX
parent: null
branch: issue/issue-087
deps: []
source_tasks: [task-004]
domain: ui
---

# issue-087: Polish VoiceInputBar send feedback and speech dictation UX

## Intent

`VoiceInputBar` currently leaves the text composer filled after sending a prompt (giving no visual confirmation that Send worked), shows no active listening indicator during Web Speech dictation, and silently does nothing when `SpeechRecognition` is unavailable. Polish `VoiceInputBar` so both text prompts and voice commands (dictation for CLI/text agents and audio upload for audio-capable models) give crisp, reliable feedback on desktop and mobile.

## Inputs

- `web/src/components/VoiceInputBar.tsx`
- `web/src/components/VoiceInputBar.test.tsx`
- `web/src/voice/recorder.ts`

## Outputs

- `VoiceInputBar` clears the textarea after `apiPost` succeeds, disables the Send button while sending (`Sending…`), and supports `Enter` (without Shift) to submit.
- During speech dictation (`model.supports_audio === false`), `VoiceInputBar` shows a visible `"Listening…"` status indicator, surfaces a clear inline notice if browser speech recognition is unavailable or errors, and lets the user review or immediately send the transcribed command.
- During audio capture (`model.supports_audio === true`), `VoiceInputBar` shows recording/uploading state and surfaces any `400` audio-unsupported `ApiError` cleanly.

## Sub-tasks

1. Update `VoiceInputBar.tsx` to clear `text` on successful send, show `Sending…` disabled state, support `Enter`-to-send (preserving `Shift+Enter` for newline), and show `"Listening…"` / unsupported-browser feedback for speech dictation.
2. Extend `web/src/voice/recorder.ts` (`onEnd`/`onError` callbacks) so `VoiceInputBar` accurately tracks when dictation starts and ends.
3. Update and expand `web/src/components/VoiceInputBar.test.tsx` to cover composer clear on send, Enter-to-send, dictation listening indicator, unsupported speech notice, and audio upload error display.

## Acceptance criteria

- [ ] Submitting a text prompt via **Send** or `Enter` posts to `/api/v1/sessions/{id}/input`, clears the textarea on success, and restores/shows inline alert on error.
- [ ] Holding **Press to speak** on a text/CLI agent starts `SpeechRecognition`, displays a visible `"Listening…"` indicator, populates the transcript, and shows a clear inline message when speech recognition is unavailable in the browser.
- [ ] Holding **Press to speak** on an audio-capable model uploads the clip to `/api/v1/sessions/{id}/input` and displays any server error inline (connected feature: `postSessionAudioInput` in `issue-086`).
- [ ] `npm --prefix web test` and `npm --prefix web run build` pass.

## Test strategy

Run `npm --prefix web test` and `npm --prefix web run build` with updated `VoiceInputBar.test.tsx` tests covering text send, Enter-to-send, speech dictation states, and audio upload flows.
