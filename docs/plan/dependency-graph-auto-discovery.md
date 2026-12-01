# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Auto-discover and persist YAML on roam up] --> task-002[task-002 Live catalog and engine reload]
  task-002 --> task-003[task-003 Rescan and provider connect API]
  task-003 --> task-004[task-004 One-tap scan and guided connect UI]
  task-003 --> task-005[task-005 Rebuild PWA and E2E verification]
  task-004 --> task-005
```
