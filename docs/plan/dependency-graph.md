# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Stop pauses without a checkpoint] --> task-002[task-002 Delete a session and keep the project]
  task-003[task-003 Show a response mark only while replying]
  task-004[task-004 Open a session on the whole page] --> task-005[task-005 Make the composer one phone row]
  task-004 --> task-006[task-006 Hide Diff and Stop until they apply]
  task-002 --> task-007[task-007 Delete a session from the side menu]
  task-004 --> task-007
```
