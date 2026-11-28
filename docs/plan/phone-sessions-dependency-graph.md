# Phone Session & Project Workspace Dependency Graph

```mermaid
flowchart TB
  task-025["task-025: Expose workspace_roots in /api/v1/capabilities (api)"] --> task-028["task-028: Rebuild embedded PWA & add phone session E2E (test)"]
  task-026["task-026: Typed workspace REST client & RoamWSClient.disconnect() (ui)"] --> task-027["task-027: Wire Projects & Sessions UI into HomePage (ui)"]
  task-027 --> task-028
```

## Layers

- **Layer 0 (parallel)**: `task-025`, `task-026`
- **Layer 1**: `task-027`
- **Layer 2**: `task-028`
