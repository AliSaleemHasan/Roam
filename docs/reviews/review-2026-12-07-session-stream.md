# Code elevation — session stream

- Date: 2026-12-07
- Mode: auto-apply
- Scope: production diff in commit `479bc121522627c134503a1c677217f04281666e` (`web/src/components/SessionStream.tsx`). Interfaces only: `SessionStreamProps` (`events`, `className`, `sendFrame`, `pty`) and `AppliedServerEvent` from `web/src/realtime/wsClient.ts`. The terminal branch was not edited. `wsClient.ts` and tests were not edited.

## Summary
Reviewed the assistant-turn grouping against all 13 dimensions. Consecutive `event.chunk` rows with `stream: "assistant"` collapse into one virtual row before `useVirtualizer`. The row keeps the first event id. The text is the chunks joined in order. A non-chunk flushes the group and becomes its own row. `pty`, or any event with `stream: "terminal"`, still returns `TerminalView` and does not paint those bytes as a paragraph.

Single responsibility holds. `sessionDisplayRows` only groups the stream for this render. `StreamEventBody` only paints one event. Both stay in this file. The file's job is the stream. Open-closed does not bite: the `event.type` switch is exhaustive and ends in `never`, and the grouping predicate was not a new variant that makes that switch wrong. Liskov and interface segregation do not apply. There is no subtype, and every prop is read. `sendFrame` is still only passed on the terminal path. Dependency inversion holds at the tested boundary. This file imports the virtualizer and the event type. It does not construct a client. The assistant and terminal tests render `SessionStream`.

DRY and KISS hold. The join is one loop and does not insert a separator. The assistant test locks `Hello ` plus `roam` as `Hello roam`. `terminalChunks` stays the separate scan that selects `TerminalView`, which has to run before the structured child mounts. Names match the behavior: `assistantHead` is the first chunk, and `displayEvent` copies that event with the joined text so the stored event is not mutated. Cyclomatic complexity is the flush guard and the two exhaustive switches. A missing virtual index still returns null. Nothing is caught or swallowed. Error encapsulation holds: `event.error` is still `role="alert"` with `text-danger`, `bg-danger-bg`, and `border-danger-border`. Separation of concerns holds: markup is here, the socket stays in `wsClient`, and permissions stay on `PermissionCard`.

No injection, secret, new write path, or unsanitized HTML. Prompts, errors, chunks, and the other non-block types are text nodes. `RichBlockCard` still receives the block object. `className` is the component prop (`h-96` from the panel), not event text. There is no `Date.now()` and no `new Client()`. The list is virtualized (`anchorTo: "end"`, `followOnAppend: true`, `measureElement`). It is not an unbounded map. `SessionsPanel` appends with a new array, so the memo reruns. Rebuilding one turn is a pass over events already in memory, not a fetch. A growing turn does not change the row count or the last key, so follow-on-append does not treat tokens as new rows. The end anchor still adjusts when the measured row grows while the reader is at the end.

`displayItemKey` returns the numeric id for an assistant row and `String(id)` for every other row. That stays. TanStack's key type accepts both, each row is only one kind, and the assistant key is the first id, which is also the `<li>` key. `missing-${index}` is only the empty slot. The `DiffDrawer` re-export stays because `RichBlockCard.test.tsx` imports it from this module.

The dominant risk is a drive-by that splits the file, retypes the assistant key, restyles the error wash, or adds the Thinking progress element. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. `sessionDisplayRows` and `StreamEventBody` were not extracted. The mixed `displayItemKey` return was left. The error wash was not restyled. A Thinking widget was not added.

## Tests
Production files were not edited.

`cd web && npx vitest run src/components/SessionStream.assistant.test.tsx src/components/SessionStream.terminal.test.tsx`

```
✓ src/components/SessionStream.assistant.test.tsx (1 test) 90ms
✓ src/components/SessionStream.terminal.test.tsx (2 tests) 222ms

 Test Files  2 passed (2)
      Tests  3 passed (3)
```

xterm logged jsdom's unimplemented `HTMLCanvasElement.prototype.getContext` during the terminal test. Both terminal tests passed.

`python3 ~/.llms/skills/orchestrate-flow/scripts/frozen_tests.py --issues-dir /home/ash/ash/code/roam/docs/plan/issues --id issue-096 --root /home/ash/.grok/worktrees/code-roam/subagent-01a2505f-ccb8-7d83-a671-8aecb706cac8 check`

```
{
  "ok": true,
  "changes": []
}
```

No test file was modified. The full `web` suite was not re-run.

## Follow-ups
None. Do not split this file. Do not change `displayItemKey` to always return a string or always return a number. Do not drop `text-danger`, `bg-danger-bg`, or `border-danger-border` from `event.error`. Do not add the Thinking progress element here; that is issue-097. Do not edit `wsClient.ts`. Do not drop the `DiffDrawer` re-export. Do not write terminal bytes into the assistant paragraph.
