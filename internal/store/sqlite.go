package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db   *sql.DB
	path string
}

var _ Store = (*SQLiteStore)(nil)

func Open(ctx context.Context, path string) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("sqlite store path must not be empty")
	}

	inMemory := isMemoryPath(path)
	existedBeforeOpen := false

	if !inMemory {
		if info, err := os.Stat(path); err == nil {
			existedBeforeOpen = info.Size() > 0
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("stat sqlite database %s: %w", path, err)
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create database directory for %s: %w", path, err)
		}
	}

	dsn := buildDSN(path, inMemory)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}

	if err := applyMigrations(ctx, db, path, !inMemory && existedBeforeOpen); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &SQLiteStore{
		db:   db,
		path: path,
	}, nil
}

func (s *SQLiteStore) DB() *sql.DB {
	return s.db
}

func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func isMemoryPath(path string) bool {
	return path == ":memory:" || strings.Contains(path, "mode=memory")
}

func buildDSN(path string, inMemory bool) string {
	params := url.Values{}
	params.Add("_pragma", "busy_timeout(5000)")
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", "synchronous(NORMAL)")
	params.Add("_pragma", "cache_size(-32000)")
	if !inMemory {
		params.Add("_pragma", "journal_mode(WAL)")
	}

	if inMemory {
		if strings.Contains(path, "?") {
			return path + "&" + params.Encode()
		}
		return path + "?" + params.Encode()
	}

	u := &url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(path),
		RawQuery: params.Encode(),
	}
	return u.String()
}
