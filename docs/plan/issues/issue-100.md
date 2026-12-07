---
id: issue-100
title: Show a response mark only while replying
parent: null
branch: issue/issue-100
deps: []
source_tasks: [task-003]
domain: ui
---

# issue-100: Show a response mark only while replying

## Intent

The Thinking mark appears for every `running` session that has no assistant chunk, including a session the user has not prompted. Show a response mark only after the user sends, and only while that turn is in flight. Animate it while motion is allowed. Leave the header status words alone.

## Inputs

- `SessionStream` in `web/src/components/SessionStream.tsx`. Today `showThinking` is true when `status === "running"` and the last assistant chunk is missing or older than 400ms.
- Frames the stream already renders: `event.input`, assistant `event.chunk`, and terminal chunks. No new websocket event.
- `statusLabel` in `web/src/components/SessionList.tsx`. Do not move it and do not change its words.
- `SessionStream.thinking.test.tsx` locks the old rule, including "no animate token". This issue replaces those expectations. Record the frozen-test allow before editing that file.

## Outputs

- The mark is hidden when the visible events contain no `event.input`, and whenever `status` is not `running`.
- After an `event.input`, the mark shows until an assistant chunk or a terminal chunk arrives and then stays quiet for 400ms. The next `event.input` shows it again. Terminal output counts. The mark is not written into `TerminalView`.
- The mark is a native `<progress aria-label="Responding">` and a sibling word Responding. It is not inside the progress element and it is not `aria-live`.
- Under `prefers-reduced-motion: no-preference` the word uses an opacity pulse no faster than three flashes in a second. Under `reduce` the word is static and the progress element has no `animate` class. No JavaScript animation loop.

## Sub-tasks

1. Replace the quiet-before-send rule with the per-turn rule above, and clear the 400ms timer on a new input, a new chunk, and a status change.
2. Render Responding, with the pulse opted in only where motion is allowed, outside the terminal.
3. Rewrite `SessionStream.thinking.test.tsx` for hide-before-send, show-while-waiting, hide-after-settle, hide-when-not-running, and no animate token under reduced motion.

## Acceptance criteria

- [ ] A `running` stream with no `event.input` has no progressbar named Responding and no Thinking progressbar. Evidence: the rewritten thinking test.
- [ ] After `event.input`, the mark is present, an assistant or terminal chunk hides it 400ms later, and a later input shows it again. Evidence: the same test with fake timers.
- [ ] `waiting_permission`, `paused_resumable`, `completed`, and `failed` hide it immediately. Evidence: the same test.
- [ ] The header row still uses `statusLabel`, so a running session list row still says Thinking. Evidence: `SessionList.test.tsx` and `SessionsPanel.status.test.tsx` stay green without an edit.

## Test strategy

Run `cd web && ./node_modules/.bin/vitest run src/components/SessionStream.thinking.test.tsx src/components/SessionList.test.tsx src/pages/SessionsPanel.status.test.tsx`. Connected surfaces on the same screen are the permission cards and the `role="alert"` error; the existing terminal and assistant tests stay green and still find their own nodes. Do not edit `cmd/roam/up_lan_test.go` or `cmd/roam/startup_ux_test.go`.
