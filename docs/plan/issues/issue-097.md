---
id: issue-097
title: Show Thinking while the agent works
parent: null
branch: issue/issue-097
deps: [issue-096]
source_tasks: [task-007]
domain: ui
---

# issue-097: Show Thinking while the agent works

## Intent

A running session shows nothing until the next token, so the phone feels stuck. When status is `running` and assistant text has been quiet for 400ms, show the word Thinking on a native progress element. Hide it while tokens are arriving, and hide it as soon as the status leaves `running`.

## Inputs

- `SessionStream` after issue-096, and `displayedStatus` in `SessionsPanel.tsx`.
- Status words from `statusLabel` in `SessionList.tsx`.
- Existing permission list, error alert, and `TerminalView` on that screen.

## Outputs

- `SessionStream` takes the displayed status. While it is `running` and the last assistant chunk is missing or older than 400ms, it renders `<progress aria-label="Thinking">` and the visible word Thinking at the end of the turn.
- A chunk younger than 400ms hides that progress. `waiting_permission`, `paused_resumable`, `completed`, and `failed` hide it immediately.
- The progress is a static ink rule. No conic spinner, no opacity loop, and no animation under `prefers-reduced-motion`. Do not also put the word in an `aria-live` region.
- In PTY mode the progress sits outside `TerminalView` and does not write into the terminal.
- The permission card and the `role="alert"` error stay mounted for their own states.

## Sub-tasks

1. Pass the displayed status into `SessionStream` and add the 400ms quiet rule with a timer cleared on each assistant chunk and on status change.
2. Render the native progress and the static rule. Keep it out of the terminal buffer.
3. Add a fake-timer Vitest for show, hide-while-streaming, return-after-quiet, hide-on-permission, and hide-on-failure.

## Acceptance criteria

- [ ] `running` with no chunk exposes a progress element named Thinking. Evidence: the new presence test.
- [ ] An assistant chunk younger than 400ms hides it, and 400ms of quiet while still `running` shows it again. Evidence: the same test with fake timers.
- [ ] `waiting_permission` hides the progress and the permission card in `SessionsPanel` remains. `failed` hides the progress and the alert text remains. Evidence: the presence test and the existing controls test.
- [ ] PTY mode still mounts `TerminalView`, and the progress is not inside it. Reduced motion adds no animation class. Evidence: the presence test. `npm test` in `web/` passes.

## Test strategy

Run `npm test` in `web/`. Mock `matchMedia` for `prefers-reduced-motion: reduce` and assert the progress rule has no animation. Connected voice, diff, and handoff tests stay green. No server or frame change.

After this issue, the slice proof is:

- `.agents/skills/verify-roam/scripts/control-roam.sh web --evidence "$ROAM_VERIFY_EVIDENCE/site-style/web-test.txt" -- test`
- `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/site-style/site-test.txt" -- test`
- `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/site-style/ui" -- all`

Then `make build-pwa` so the embedded binary serves the new screen. Land on `merge/progress-till-now`, not `main`.
