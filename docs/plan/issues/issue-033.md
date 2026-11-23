---
id: issue-033
title: Add zero-config voice bar with native audio and Web Speech API
parent: issue-031
branch: issue/issue-031
deps: [issue-032]
source_tasks: [task-014]
domain: ui
---

# issue-033: Add zero-config voice bar with native audio and Web Speech API

## Intent
Provide effortless mobile voice and text prompting with zero third-party STT dependencies: stream recorded audio directly when the active model supports audio, and fall back to browser `Web Speech API` / OS dictation for text-only CLIs.

## Inputs
- `issue-032` (`web/src/components/HandoffModal.tsx`)

## Outputs
- `web/src/components/VoiceInputBar.tsx`, `web/src/voice/recorder.ts`

## Sub-tasks
1. Build `VoiceInputBar` combining an auto-growing text composer, skill quick-picker chip, and press-to-speak microphone control.
2. When the active model declares `supports_audio: true`, capture audio via `MediaRecorder` (<= 15 MB cap) and upload multipart to `POST /api/v1/sessions/:id/input`.
3. For text-only agents/models, use browser `SpeechRecognition` (with clean fallback to standard keyboard dictation when unsupported) to populate/send the prompt text.

## Acceptance criteria
- [ ] Audio-capable models upload recorded `Blob` via `multipart/form-data` with recording timer and cancel button.
- [ ] Text-only models transcribe via `Web Speech API` when available and gracefully degrade to keyboard dictation when unavailable.
- [ ] Microphone permission denial displays a clear non-blocking message without breaking text input.

## Test strategy
Vitest unit tests in `VoiceInputBar.test.tsx` mocking `MediaRecorder` and `SpeechRecognition` for both audio-capable and text-only models.
