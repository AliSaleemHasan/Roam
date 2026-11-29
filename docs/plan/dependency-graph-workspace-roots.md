# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 roam init]
  task-002[task-002 Site example]
  task-003[task-003 Phone path check]
  task-001 --> task-002
  task-001 --> task-003
```
