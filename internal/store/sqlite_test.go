package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/store"
)

var expectedTables = []string{
	"daemon_meta",
	"projects",
	"sessions",
	"events",
	"checkpoints",
	"permission_prompts",
	"devices",
	"pairing_tokens",
	"idempotency_keys",
	"audit_log",
}

var expectedIndexes = []string{
	"UX_events_session_id",
	"IDX_sessions_proj_updated",
	"IDX_checkpoints_session",
	"IDX_perm_session_status",
	"IDX_audit_created",
	"IDX_idem_expires",
}

func assertSchemaObjects(t *testing.T, db *sql.DB) {
	t.Helper()

	tables := queryMasterNames(t, db, "table")
	for _, want := range expectedTables {
		if !tables[want] {
			t.Errorf("missing table %q in sqlite_master", want)
		}
	}

	indexes := queryMasterNames(t, db, "index")
	for _, want := range expectedIndexes {
		if !indexes[want] {
			t.Errorf("missing index %q in sqlite_master", want)
		}
	}
}

func queryMasterNames(t *testing.T, db *sql.DB, objType string) map[string]bool {
	t.Helper()

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = ?`, objType)
	if err != nil {
		t.Fatalf("query sqlite_master for %s: %v", objType, err)
	}
	defer rows.Close()

	found := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan sqlite_master %s name: %v", objType, err)
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate sqlite_master %s rows: %v", objType, err)
	}
	return found
}

func assertCommonPragmas(t *testing.T, db *sql.DB) {
	t.Helper()

	var synchronous int
	if err := db.QueryRow(`PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatalf("read PRAGMA synchronous: %v", err)
	}
	if synchronous != 1 {
		t.Errorf("PRAGMA synchronous = %d, want 1 (NORMAL)", synchronous)
	}

	var busyTimeout int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("read PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Errorf("PRAGMA busy_timeout = %d, want 5000", busyTimeout)
	}

	var foreignKeys int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("read PRAGMA foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("PRAGMA foreign_keys = %d, want 1 (ON)", foreignKeys)
	}

	var cacheSize int
	if err := db.QueryRow(`PRAGMA cache_size`).Scan(&cacheSize); err != nil {
		t.Fatalf("read PRAGMA cache_size: %v", err)
	}
	if cacheSize != -32000 {
		t.Errorf("PRAGMA cache_size = %d, want -32000", cacheSize)
	}
}

func TestOpenFileBackedDBAppliesPragmasAndSchema(t *testing.T) {
	var _ store.Store = (*store.SQLiteStore)(nil)

	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "roam.db")

	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open(%q): %v", dbPath, err)
	}
	defer s.Close()

	db := s.DB()

	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("read PRAGMA journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Errorf("PRAGMA journal_mode = %q, want %q", journalMode, "wal")
	}

	assertCommonPragmas(t, db)
	assertSchemaObjects(t, db)

	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (
			id, project_id, agent_id, model_id, worktree_path,
			branch, status, native_session_id, last_event_id, updated_at
		) VALUES (
			'sess-orphan', 'proj-does-not-exist', 'claude', 'sonnet', '/tmp/wt',
			'main', 'running', '', 0, 1700000000
		)
	`)
	if err == nil {
		t.Error("expected foreign key violation when inserting session for nonexistent project, got nil")
	}
}

func TestOpenInMemoryDBAppliesPragmasAndSchema(t *testing.T) {
	ctx := context.Background()

	s, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open(:memory:): %v", err)
	}
	defer s.Close()

	assertCommonPragmas(t, s.DB())
	assertSchemaObjects(t, s.DB())
}

func TestOpenReRunIsIdempotentWithoutDuplicateBackups(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "roam.db")

	first, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("initial store.Open: %v", err)
	}

	_, err = first.DB().ExecContext(ctx, `
		INSERT INTO projects (id, name, path, vcs_type, forge_type, forge_remote, updated_at)
		VALUES ('proj-1', 'roam', '/tmp/roam', 'git', 'github', 'origin', 1700000000)
	`)
	if err != nil {
		first.Close()
		t.Fatalf("insert project: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close initial store: %v", err)
	}

	backupsBefore, err := filepath.Glob(dbPath + ".bak.*")
	if err != nil {
		t.Fatalf("glob backups before reopen: %v", err)
	}

	second, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen store.Open: %v", err)
	}
	defer second.Close()

	assertSchemaObjects(t, second.DB())

	var name string
	if err := second.DB().QueryRowContext(ctx, `SELECT name FROM projects WHERE id = 'proj-1'`).Scan(&name); err != nil {
		t.Fatalf("read persisted project after reopen: %v", err)
	}
	if name != "roam" {
		t.Errorf("persisted project name = %q, want %q", name, "roam")
	}

	backupsAfter, err := filepath.Glob(dbPath + ".bak.*")
	if err != nil {
		t.Fatalf("glob backups after reopen: %v", err)
	}
	if len(backupsAfter) != len(backupsBefore) {
		t.Errorf("re-running migrations created duplicate backups: before=%v after=%v", backupsBefore, backupsAfter)
	}
}

func TestOpenExistingDBBacksUpBeforePendingMigration(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "roam.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open seed sqlite file: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		CREATE TABLE pre_upgrade_marker (note TEXT NOT NULL);
		INSERT INTO pre_upgrade_marker (note) VALUES ('before-migration');
	`); err != nil {
		rawDB.Close()
		t.Fatalf("seed pre-migration sqlite file: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close seed sqlite file: %v", err)
	}

	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open on existing pre-migration DB: %v", err)
	}
	assertSchemaObjects(t, s.DB())
	if err := s.Close(); err != nil {
		t.Fatalf("close migrated store: %v", err)
	}

	backups, err := filepath.Glob(dbPath + ".bak.*")
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	if len(backups) != 1 {
		t.Fatalf("expected 1 backup matching %s.bak.<version>, got %d: %v", dbPath, len(backups), backups)
	}

	backupPath := backups[0]
	versionSuffix := strings.TrimPrefix(backupPath, dbPath+".bak.")
	if version, err := strconv.Atoi(versionSuffix); err != nil || version < 0 {
		t.Errorf("backup %q does not have a valid numeric version suffix %q", backupPath, versionSuffix)
	}

	bakDB, err := sql.Open("sqlite", backupPath)
	if err != nil {
		t.Fatalf("open backup sqlite file %q: %v", backupPath, err)
	}
	defer bakDB.Close()

	var note string
	if err := bakDB.QueryRowContext(ctx, `SELECT note FROM pre_upgrade_marker`).Scan(&note); err != nil {
		t.Fatalf("read pre_upgrade_marker from backup: %v", err)
	}
	if note != "before-migration" {
		t.Errorf("backup pre_upgrade_marker = %q, want %q", note, "before-migration")
	}

	bakTables := queryMasterNames(t, bakDB, "table")
	if bakTables["projects"] {
		t.Error("backup already contains projects table; backup must be written before mutating schema")
	}

	reopened, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen after migration: %v", err)
	}
	defer reopened.Close()

	backupsAfterReopen, err := filepath.Glob(dbPath + ".bak.*")
	if err != nil {
		t.Fatalf("glob backups after reopen: %v", err)
	}
	if len(backupsAfterReopen) != 1 {
		t.Errorf("expected backup count to remain 1 on reopen, got %d: %v", len(backupsAfterReopen), backupsAfterReopen)
	}
}
