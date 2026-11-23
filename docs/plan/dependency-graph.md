# Dependency graph

Tasks from `plan.md` §9. An arrow means "must complete before".

```mermaid
flowchart LR
  task-001[task-001 Init Go repo & logger] --> task-002[task-002 SQLite WAL Store]
  task-001 --> task-003[task-003 YAML config & keychain]
  task-001 --> task-004[task-004 Git VCS & worktrees]
  task-001 --> task-005[task-005 Forge adapters]
  task-001 --> task-016[task-016 Public static site]

  task-003 --> task-006[task-006 Auto-discovery & skills]
  task-002 --> task-007[task-007 tsnet WhoIs & QR auth]
  task-003 --> task-007

  task-004 --> task-008[task-008 Built-in MCP/Tool server]
  task-005 --> task-008
  task-006 --> task-008

  task-003 --> task-009[task-009 ACP & PTY adapters]
  task-008 --> task-009
  task-003 --> task-010[task-010 OpenAI-compat tool loop]
  task-008 --> task-010

  task-002 --> task-011[task-011 Session Engine & handoff]
  task-004 --> task-011
  task-009 --> task-011
  task-010 --> task-011

  task-006 --> task-012[task-012 REST API & WS replay hub]
  task-007 --> task-012
  task-011 --> task-012

  task-012 --> task-013[task-013 PWA scaffold & WS client]
  task-013 --> task-014[task-014 PWA rich blocks & voice UI]

  task-012 --> task-015[task-015 Embed PWA & roam CLI]
  task-014 --> task-015

  task-015 --> task-017[task-017 Fake-agent E2E & security tests]
  task-016 --> task-018[task-018 Release pipeline & CI]
  task-017 --> task-018
```
