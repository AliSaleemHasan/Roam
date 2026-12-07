---
id: issue-096
title: Grow assistant text in one turn
parent: null
branch: issue/issue-096
deps: [issue-094]
source_tasks: [task-006]
domain: ui
---

# issue-096: Grow assistant text in one turn

## Intent

`SessionStream` paints every assistant chunk as its own virtual row, so a token stream jumps. Join consecutive assistant chunks into one turn that grows in place. Leave the PTY path on `TerminalView`.

## Inputs

- `web/src/components/SessionStream.tsx` and `SessionStream.terminal.test.tsx`.
- `AppliedServerEvent` in `web/src/realtime/wsClient.ts`. Chunks already carry `stream: "assistant"` or `stream: "terminal"`.
- The virtualizer is `@tanstack/react-virtual`, anchored to the end.

## Outputs

- Before virtualization, consecutive `event.chunk` rows with assistant stream collapse into one display row. The row key is the first event id. The text is the chunks joined in order.
- A non-chunk event ends the group. Terminal chunks are not part of the group.
- If `pty` is set, or any chunk has `stream: "terminal"`, the component still renders `TerminalView` and does not merge those bytes into a paragraph.
- A Vitest that renders `Hello ` then `roam` as one row reading `Hello roam`.

## Sub-tasks

1. Group assistant chunks in the structured path and keep the virtualizer follow-on-append behavior.
2. Keep the terminal branch byte-for-byte in behavior. Do not write into the xterm buffer from the grouped paragraph.
3. Add the two-chunk test and leave `SessionStream.terminal.test.tsx` passing.

## Acceptance criteria

- [ ] Two assistant chunks render as one row whose text is the concatenation in event order. Evidence: the new Vitest.
- [ ] A terminal chunk still selects `TerminalView` and is absent from an assistant paragraph. Evidence: `SessionStream.terminal.test.tsx`.
- [ ] User input, errors, and rich blocks still render as their own rows between groups. Evidence: the structured render test includes one input and one error around the chunks.
- [ ] `npm test` in `web/` passes. No change to `wsClient.ts` or the server.

## Test strategy

Run `npm test` in `web/`. Connected features are the session controls from issue-094 and the terminal resize and keystroke path. This issue does not add the Thinking progress element.
