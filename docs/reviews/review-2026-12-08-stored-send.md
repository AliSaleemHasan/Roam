# Code elevation — stored session send

- Date: 2026-12-08
- Mode: auto-apply
- Scope: `internal/session/engine.go`, `internal/server/handlers_sessions.go` (`f58acde6a7024b40655e9b4eb45268cd7ae4dad2..HEAD`)

## Summary
Reviewed the stored-send diff against all 13 dimensions. A session that is not in the engine map now continues through `Resume`. Text is the override prompt, once, and is not also passed to `SendInput`. Audio resumes with an empty override, then one live `SendInput` of the clip. A live `running` or `waiting_permission` session still sends without resume. The allow-list matches the old terminal-or-paused rejection for every defined state. The audio route still requires a stored row, still rejects an empty file before the engine, and still sits behind the device cookie and origin check. Unknown ids stay `session: not found`. No new query loop and no transaction held across agent IO.

The dominant risk is a second resume: the audio path re-enters `SendInput`, and a raw terminal keystroke now uses the same stored continue rule. Neither one breaks the issue's once-only delivery on the composer path. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Cyclomatic complexity — audio send re-enters SendInput
- File: `internal/session/engine.go:348`
- Smell: After `Resume` publishes the map entry, audio calls `SendInput` again. That call is the stored entry point. The tests keep the provider event stream open, so the second call hits the live allow-list and delivers the clip once. If `runSession` has already dropped a terminal row, the same call resumes again instead of stopping. `Resume` only removes the map entry after the event stream ends, so this is not the composer path.
- Change: Not applied. Sending on the managed session just resumed would fail closed. A lock that covers that handoff is the same Stop-versus-Resume gap left as a plan item.
- Status: deferred

### [NICE-TO-HAVE] Separation of concerns — raw terminal input uses the stored continue rule
- File: `internal/session/engine.go:334`, `internal/server/ws_hub.go:199`
- Smell: `SendInput` used to return `session: not found` when the process was not holding the row. `terminal.input` writes raw keystrokes through that method and ignores the error. A stored PTY transcript now resumes with the keystroke as the override prompt. Composer text and audio do not set `Raw`. Replay still only reads stored events and leaves the map empty.
- Change: Not applied. Skipping `Raw` on the stored path would be a new branch. The issue's continue rule is for composer text and audio.
- Status: deferred

## Tests
Production files were not edited, so `go test ./internal/session/ ./internal/server/ -count=1 -timeout 180s` was not run.

## Follow-ups
- `ACPAdapter.Resume` still does not send `OverridePrompt`, and `StartSession` still does not send `InitialPrompt`. This diff passes text once on the resume request. A real ACP process does not see `session/prompt`. The resume review left that for a plan. Do not branch on agent id here.
- `OpenAIAdapter.Resume` completes `OverridePrompt` even when it is empty. Stored audio therefore runs an empty turn before `SendInput` on that adapter. The engine passes `""` because resume forwards only a non-empty prompt. Any skip belongs in the adapter.
- A paused row this process still holds stays on the live gate and returns invalid transition. The issue's paused proof is a fresh engine that is not holding the row.
