# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Delete stale e2e tests]
  task-002[task-002 goreleaser check]
```

`task-001` and `task-002` have no dependency on each other.
