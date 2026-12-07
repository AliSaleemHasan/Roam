# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Web tokens follow the site] --> task-002[task-002 App shell follows the site chrome]
  task-002 --> task-003[task-003 Restyle pair, projects, and device]
  task-002 --> task-004[task-004 Restyle session screens and controls]
  task-004 --> task-006[task-006 Assistant text grows in one turn]
  task-006 --> task-007[task-007 Show Thinking while the agent works]
  task-005[task-005 Site copy matches the live MVP]
```
