# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Diff and Stop] --> task-002[task-002 Welcome menu]
  task-002 --> task-003[task-003 Session modal]
  task-003 --> task-004[task-004 Project and Device]
```
