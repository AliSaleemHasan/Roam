# Dependency graph — Startup DX & Phone Testing

Tasks from `startup-dx-plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-019[task-019 Surface tsnet interactive login URL & QR] --> task-021[task-021 Makefile dev-phone & startup UX tests]
  task-020[task-020 Phone-reachable LAN testing & multi-origin] --> task-021
```
