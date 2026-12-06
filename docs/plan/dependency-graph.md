# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Live WSHub fan-out & WS client] --> task-003[task-003 xterm.js TerminalView & RichBlockCard]
  task-002[task-002 Universal real-PTY bridge] --> task-003
  task-001 --> task-005[task-005 Mount PermissionCard, HandoffModal, DiffDrawer]
  task-003 --> task-006[task-006 Rebuild PWA & real-agent MVP E2E]
  task-004[task-004 End-to-end voice audio & dictation] --> task-006
  task-005 --> task-006
```
