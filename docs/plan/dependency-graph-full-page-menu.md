# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Full-page menu] --> task-002[task-002 Newest session or list]
  task-002 --> task-003[task-003 Visible message field]
  task-003 --> task-004[task-004 Composer above keyboard]
```
