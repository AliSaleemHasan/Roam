# Roam Pairing Fix Dependency Graph

```mermaid
flowchart TB
  task-022["task-022: Fix LAN HTTP cookie Secure flag & error copy (api)"] --> task-024["task-024: Rebuild embedded PWA & add pairing E2E tests (test)"]
  task-023["task-023: Fix /api/v1/me paired_at parsing & PairPage UX (ui)"] --> task-024
```

## Layers

- **Layer 0 (parallel)**: `task-022`, `task-023`
- **Layer 1**: `task-024`
