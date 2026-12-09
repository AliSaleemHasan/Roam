# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Order event.input before agent reply]
  task-002[task-002 ACP streams & file-link chips] --> task-003[task-003 Immediate Working/Thinking indicator]
  task-002 --> task-004[task-004 Clean terminal-inspired accent tokens]
```
