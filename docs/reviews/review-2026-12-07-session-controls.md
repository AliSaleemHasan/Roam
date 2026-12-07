# Code elevation — session controls

- Date: 2026-12-07
- Mode: auto-apply
- Scope: production diff after `4d765921a8f86be10f5fd2877c9d72bef4c66d6b` in `web/src/components/PermissionCard.tsx`, `web/src/components/DiffDrawer.tsx`, `web/src/components/HandoffModal.tsx`, and `web/src/components/VoiceInputBar.tsx` (commits `69d8b36`, `d81515d`, `3841969`). Interfaces only: `PermissionCard` props (`sessionId`, `permissionId`, `toolName`, `detail`, `onResolved`), `DiffDrawer` `projectId`, `HandoffModal` props (session status, agents, models, checkpoint summary, `onSessionUpdated`), and `VoiceInputBar` props (`sessionId`, `model`). `RichBlockCard` and `SessionStream` were not edited. Tests were not edited.

## Summary
Reviewed the restyle against all 13 dimensions. The diff swaps accent and danger washes for ink, quiet, and a hairline rule, and replaces four local `errorMessage` copies with `formatApiError`. Handlers, button names, `showModal`, and focus behavior stay.

Single responsibility holds. `PermissionCard` shows one tool request and posts one decision. `DiffDrawer` loads the file stat, then one hunk. `HandoffModal` branches on `running` and `paused_resumable`. `VoiceInputBar` owns the composer and the press-to-speak hold. Open-closed does not bite: `SessionActions` is exhaustive over that two-value union, and the recording, dictation, and capture switches end in `never`. No new variant was added. Liskov and interface segregation do not apply: there is no subtype, and every prop on these four components is read. Dependency inversion holds at the tested boundary. These files call `apiPost`, `apiGet`, and `apiPostForm`. The component tests fake `fetch` above that client. `formatApiError` only reads the existing problem detail, then the title, then `Error.message`, then the same fallback sentence each caller already used. DRY and KISS hold for policy. Session and permission ids still go through `rejectUnsafePathId` (`/^[A-Za-z0-9_-]+$/`) once. The diff query is built with `URLSearchParams`. The repeated ink, quiet, and hairline utilities are presentational glue, not an authorization rule. `HandoffModal` keeps `flex-1` on its local `controlClass`. `VoiceInputBar` does not. Those two strings were not unified. No second error helper was extracted. Names stay Allow, Deny, Stop, Resume, Switch Model, Handoff, Press to speak, Send, and Cancel. Cyclomatic complexity is the existing pending, cancel, and epoch guards. The `openDialog` catch still falls through to `dialog.open` only when `showModal` throws and the dialog is closed. That is the existing fallback, not a swallowed request. Request failures still set a visible sentence. Error encapsulation holds: an alert still shows the problem detail, which the chrome test locks for the diff. Separation of concerns holds: markup is in these files, HTTP stays in the API client, the path rule stays in `pathId`, and recording stays in `voice/recorder`. No injection, unsanitized HTML, secret, new write path, or user-supplied fetch URL. Tool names, details, notes, file paths, hunks, and errors are text nodes. The `Blob` `arrayBuffer` shim only defines the method when it is missing. The chrome test and the allow, deny, handoff, and voice tests still drive the same handlers. `Date.now()` only ticks the recording clock, which those voice tests already cover. There is no `new Client()`. `DiffDrawer` still fetches in `useEffect`, but it paints "Loading diff" before `apiGet` and does not block a route change. The restyle did not add that fetch. The file list is one project's changed files, keyed by path, and a hunk loads only for the opened file. It is not an unbounded `ScrollView` map and not an N+1 loop.

The dominant risk is a drive-by extract that drops a token the frozen chrome test locks (`min-h-11`, `rounded`, `border`, `bg-fg`, `text-canvas`) or puts back `bg-accent`, `text-danger`, `bg-danger-bg`, or `rounded-2xl`. That was not done. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] DRY and KISS — ink, quiet, and hairline classes are copied onto each control
- File: `web/src/components/PermissionCard.tsx:88`, `web/src/components/PermissionCard.tsx:98`, `web/src/components/HandoffModal.tsx:225`, `web/src/components/VoiceInputBar.tsx:193`, `web/src/components/DiffDrawer.tsx:234`
- Smell: Allow, Deny, Stop, Resume, Switch Model, Handoff, Press to speak, Send, and Cancel repeat the site button utilities. The error sentences repeat the hairline rule. Handoff and Voice each keep a local `controlClass`, and those two strings differ by `flex-1`.
- Change: Not applied. The site rule is to repeat these utilities. A shared button or a cross-file constant would not remove a side effect, and the chrome test locks `min-h-11`, `rounded`, `border`, `bg-fg`, and `text-canvas` on the ink buttons.
- Status: deferred

## Tests
Production files were not edited.

`cd web && ./node_modules/.bin/vitest run src/components/sessionControls.chrome.test.tsx src/components/PermissionCard.test.tsx src/components/HandoffModal.test.tsx src/components/VoiceInputBar.test.tsx src/components/VoiceInputBar.feedback.test.tsx`

```
✓ src/components/PermissionCard.test.tsx (1 test) 153ms
✓ src/components/sessionControls.chrome.test.tsx (4 tests) 233ms
✓ src/components/HandoffModal.test.tsx (3 tests) 308ms
✓ src/components/VoiceInputBar.test.tsx (3 tests) 316ms
✓ src/components/VoiceInputBar.feedback.test.tsx (3 tests) 318ms

 Test Files  5 passed (5)
      Tests  14 passed (14)
```

`python3 ~/.llms/skills/orchestrate-flow/scripts/frozen_tests.py --issues-dir /home/ash/ash/code/roam/docs/plan/issues --id issue-094 --root /home/ash/.grok/worktrees/code-roam/subagent-01a25042-9e5b-7943-8e11-08274d5e436e check`

```
{
  "ok": true,
  "changes": []
}
```

No test file was modified. The full `web` suite was not re-run.

## Follow-ups
None. Do not strip `min-h-11`, `rounded`, `border`, `bg-fg`, or `text-canvas` from the ink buttons, and do not put `bg-accent`, `text-danger`, `bg-danger-bg`, `rounded-2xl`, or `uppercase` back. Do not add a Button or a shared class constant, and do not give the voice control class `flex-1`. Do not undo `formatApiError`. Do not change `showModal`, button names, or focus behavior.
