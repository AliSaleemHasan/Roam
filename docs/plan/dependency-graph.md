# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Refine dark & light tokens] --> task-003[task-003 Lazy highlight & RichBlockCard]
  task-002[task-002 Block-memoized Markdown renderer] --> task-003
  task-001 --> task-004[task-004 Wire SessionStream & UI polish]
  task-003 --> task-004
```
