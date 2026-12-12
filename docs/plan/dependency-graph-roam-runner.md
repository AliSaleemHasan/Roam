# Dependency graph — Roam standalone `roam-runner` CLI

```mermaid
flowchart LR
    task001["task-001: internal/runner facade"]
    task002["task-002: cmd/roam-runner CLI"]
    task003["task-003: Makefile & GoReleaser"]
    task004["task-004: E2E tests & batch-apply guide"]

    task001 --> task002
    task002 --> task003
    task002 --> task004
```

## Layers

- **Layer 0:** `task-001`
- **Layer 1:** `task-002`
- **Layer 2 (parallel):** `task-003`, `task-004`
