package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *SQLiteStore) CreatePairingToken(ctx context.Context, token PairingToken) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO pairing_tokens (token_hash, expires_at, used_at)
		VALUES (?, ?, ?)
	`, token.TokenHash, token.ExpiresAt, token.UsedAt)
	if err != nil {
		return fmt.Errorf("create pairing token: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ConsumePairingToken(ctx context.Context, tokenHash string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE pairing_tokens
		SET used_at = ?
		WHERE token_hash = ?
		  AND used_at IS NULL
		  AND expires_at > ?
	`, now, tokenHash, now)
	if err != nil {
		return fmt.Errorf("consume pairing token: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("consume pairing token rows affected: %w", err)
	}
	if rows == 0 {
		return ErrTokenInvalid
	}
	return nil
}

func (s *SQLiteStore) CreateDevice(ctx context.Context, d Device) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO devices (id, name, tailscale_user, cookie_hash, expires_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, d.ID, d.Name, d.TailscaleUser, d.CookieHash, d.ExpiresAt, d.RevokedAt)
	if err != nil {
		return fmt.Errorf("create device %q: %w", d.ID, err)
	}
	return nil
}

func (s *SQLiteStore) GetDeviceByCookieHash(ctx context.Context, cookieHash string) (Device, error) {
	now := time.Now().Unix()
	var d Device
	var revokedAt sql.NullInt64

	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, tailscale_user, cookie_hash, expires_at, revoked_at
		FROM devices
		WHERE cookie_hash = ?
		  AND revoked_at IS NULL
		  AND expires_at > ?
	`, cookieHash, now).Scan(
		&d.ID,
		&d.Name,
		&d.TailscaleUser,
		&d.CookieHash,
		&d.ExpiresAt,
		&revokedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, fmt.Errorf("get device by cookie hash: %w", err)
	}
	if revokedAt.Valid {
		ts := revokedAt.Int64
		d.RevokedAt = &ts
	}
	return d, nil
}

func (s *SQLiteStore) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, tailscale_user, cookie_hash, expires_at, revoked_at
		FROM devices
		ORDER BY expires_at DESC, id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		var revokedAt sql.NullInt64
		if err := rows.Scan(
			&d.ID,
			&d.Name,
			&d.TailscaleUser,
			&d.CookieHash,
			&d.ExpiresAt,
			&revokedAt,
		); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		if revokedAt.Valid {
			ts := revokedAt.Int64
			d.RevokedAt = &ts
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

func (s *SQLiteStore) RevokeDevice(ctx context.Context, id string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE devices
		SET revoked_at = COALESCE(revoked_at, ?)
		WHERE id = ?
	`, now, id)
	if err != nil {
		return fmt.Errorf("revoke device %q: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke device %q rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
