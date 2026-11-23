---
id: issue-003
title: Define SQLite WAL bootstrap, schema migrations, and pre-upgrade backup
parent: null
branch: issue/issue-003
deps: [issue-002]
source_tasks: [task-002]
domain: data
---

# issue-003: Define SQLite WAL bootstrap, schema migrations, and pre-upgrade backup

## Intent
Bootstrap the embedded pure-Go SQLite database (`modernc.org/sqlite`) in WAL mode with embedded transactional migrations and automatic pre-migration `.bak.<version>` backups.

## Inputs
- `docs/plan/plan.md` §5
- `issue-002` (`internal/logging`)

## Outputs
- `internal/store/store.go`, `internal/store/sqlite.go`, `internal/store/migrations/0001_init.sql`

## Sub-tasks
1. Define the `Store` interface and open `modernc.org/sqlite` applying pragmas (`journal_mode=WAL`, `synchronous=NORMAL`, `busy_timeout=5000`, `foreign_keys=ON`, `cache_size=-32000`).
2. Write `0001_init.sql` creating all 10 tables (`daemon_meta`, `projects`, `sessions`, `events`, `checkpoints`, `permission_prompts`, `devices`, `pairing_tokens`, `idempotency_keys`, `audit_log`) and hot composite indexes.
3. Implement transactional embedded migration runner that backs up `roam.db` to `roam.db.bak.<version>` before applying pending migrations.

## Acceptance criteria
- [ ] Opening a file-backed DB sets `WAL` mode, foreign keys ON, and creates all 10 tables and 6 indexes.
- [ ] Re-running migrations is idempotent and creates no duplicate backups.
- [ ] Pending migration on an existing DB writes `roam.db.bak.<version>` before mutating schema.

## Test strategy
`go test ./internal/store/...` using both `:memory:` and `t.TempDir()` SQLite files verifying pragmas, indexes, and backup creation.
