# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Resume a stored session] --> task-002[task-002 Send to that session]
  task-002 --> task-003[task-003 Switch model on that session]
  task-003 --> task-004[task-004 Expire a detached permission]
```
