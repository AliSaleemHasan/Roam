# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Hide the tab bar inside an open session] --> task-002[task-002 Pin a borderless composer under the transcript]
  task-002 --> task-003[task-003 Move connect and scan into the menu]
  task-003 --> task-004[task-004 Move session actions into the menu]
  task-004 --> task-005[task-005 Make the menu the only navigation]
```
