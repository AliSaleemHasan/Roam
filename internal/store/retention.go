package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *SQLiteStore) GetIdempotencyKey(ctx context.Context, key string) (IdempotencyKey, error) {
	var k IdempotencyKey
	err := s.db.QueryRowContext(ctx, `
		SELECT key, device_id, route, status_code, response_json, expires_at
		FROM idempotency_keys
		WHERE key = ?
	`, key).Scan(
		&k.Key,
		&k.DeviceID,
		&k.Route,
		&k.StatusCode,
		&k.ResponseJSON,
		&k.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return IdempotencyKey{}, ErrNotFound
	}
	if err != nil {
		return IdempotencyKey{}, fmt.Errorf("get idempotency key %q: %w", key, err)
	}
	return k, nil
}

func (s *SQLiteStore) PutIdempotencyKey(ctx context.Context, k IdempotencyKey) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO idempotency_keys (key, device_id, route, status_code, response_json, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			device_id = excluded.device_id,
			route = excluded.route,
			status_code = excluded.status_code,
			response_json = excluded.response_json,
			expires_at = excluded.expires_at
	`, k.Key, k.DeviceID, k.Route, k.StatusCode, k.ResponseJSON, k.ExpiresAt)
	if err != nil {
		return fmt.Errorf("put idempotency key %q: %w", k.Key, err)
	}
	return nil
}

func (s *SQLiteStore) PruneExpired(ctx context.Context, now time.Time) error {
	cutoff := now.Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin prune expired tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM pairing_tokens
		WHERE expires_at <= ?
	`, cutoff); err != nil {
		return fmt.Errorf("prune expired pairing tokens: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM idempotency_keys
		WHERE expires_at <= ?
	`, cutoff); err != nil {
		return fmt.Errorf("prune expired idempotency keys: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit prune expired tx: %w", err)
	}
	return nil
}
