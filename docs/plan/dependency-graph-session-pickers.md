# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Expose agent models]
  task-002[task-002 Reject other models]
  task-003[task-003 Session dropdowns]
  task-001 --> task-002
  task-001 --> task-003
```
