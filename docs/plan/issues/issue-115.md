---
id: issue-115
title: Send to a session the process is not holding
parent: issue-114
branch: issue/issue-114
deps: [issue-114]
source_tasks: [task-002]
domain: api
---

# issue-115: Send to a session the process is not holding

## Intent

The composer posts `POST /api/v1/sessions/{id}/input` for every open session. When the process is not holding that row, text comes back as `session: not found`. Audio is refused earlier when the stored status is not `running` or `waiting_permission`. The message must be delivered once.

## Inputs

- Issue 114 attaches a stored row and can resume it.
- Text input calls `SendInput` only. Audio calls `sessionAcceptsInput` on the stored status first.
- `VoiceInputBar` already shows `problem.detail` and does not need a layout change.
- A live `running` session already accepts `SendInput`.

## Outputs

- Text to a stored row that is not running uses the issue 114 continue rule and delivers the text once. Reopening a native session does not also paste the checkpoint brief. A fresh start carries the brief and the text in that one prompt, and does not also `SendInput` the same text.
- Audio uses the engine too. A paused, completed, failed, or detached row gets one audio `SendInput` and no empty text prompt. An empty file stays 400.
- A live `running` or `waiting_permission` session does not resume first.
- Unknown id stays 404 `session: not found`. Success stays 202 with one accepted user event.

## Sub-tasks

1. Continue a detached or paused session from text input and record the text once.
2. Let audio reach the engine for a stored status that is not currently running.
3. Keep the live running path on `SendInput` alone.

## Acceptance criteria

- [ ] Text to a stored ACP row on a fresh engine returns 202, reopens the native session, and the provider sees that text once without the checkpoint brief. Text to a stored PTY row starts once and that prompt contains the brief and the text. Evidence: `go test ./internal/session/ ./internal/server/ -count=1`.
- [ ] Audio to a paused stored row returns 202, with one audio input and no empty text prompt. Evidence: the same test.
- [ ] `SendInput` on a live running session does not call `Resume`. Evidence: the same test.
- [ ] An unknown id stays 404 `session: not found`. The existing live audio test and the composer tests are not edited. Websocket replay of a session that is not in the map still returns stored events.

## Test strategy

New test files only. Fixture: a store row, a fresh engine, then JSON text and a small audio multipart body. Proof is `go test` output. Do not edit existing tests. The composer and the microphone already call this route.
