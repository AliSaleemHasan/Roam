# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Remove unused VCS MCP tools] --> task-002[task-002 Trim internal/vcs to read-only]
  task-003[task-003 Isolate roam up tests from host discovery]
```
