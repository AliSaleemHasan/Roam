# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Remove internal/forge and go-scm] --> task-002[task-002 Clean discovery and server forge fields]
  task-002 --> task-003[task-003 Clean web and site forge refs]
  task-003 --> task-004[task-004 Rebuild PWA and verify suite]
```
