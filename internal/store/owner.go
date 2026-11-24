package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *SQLiteStore) GetOwner(ctx context.Context) (string, error) {
	var owner string
	err := s.db.QueryRowContext(ctx, `SELECT owner_login FROM daemon_meta WHERE id = 1`).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get owner: %w", err)
	}
	return owner, nil
}

func (s *SQLiteStore) SetOwnerIfEmpty(ctx context.Context, ownerLogin string) (bool, error) {
	if strings.TrimSpace(ownerLogin) == "" {
		return false, errors.New("store: owner login must not be empty")
	}

	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO daemon_meta (id, owner_login, schema_version, updated_at)
		VALUES (1, ?, 0, ?)
		ON CONFLICT(id) DO UPDATE SET
			owner_login = excluded.owner_login,
			updated_at = excluded.updated_at
		WHERE daemon_meta.owner_login = ''
	`, ownerLogin, now)
	if err != nil {
		return false, fmt.Errorf("set owner: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set owner rows affected: %w", err)
	}
	return rows > 0, nil
}
