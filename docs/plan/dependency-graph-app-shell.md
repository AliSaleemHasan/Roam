# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Site tokens]
  task-002[task-002 Shell and pair]
  task-003[task-003 Session surfaces]
  task-004[task-004 Native dialogs]
  task-001 --> task-002
  task-001 --> task-003
  task-001 --> task-004
```
