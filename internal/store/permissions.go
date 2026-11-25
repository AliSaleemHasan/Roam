package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *SQLiteStore) CreatePermissionPrompt(ctx context.Context, p PermissionPrompt) error {
	if p.PayloadJSON == "" {
		p.PayloadJSON = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO permission_prompts (id, session_id, tool_name, payload_json, status, decided_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, p.ID, p.SessionID, p.ToolName, p.PayloadJSON, p.Status, p.DecidedAt)
	if err != nil {
		return fmt.Errorf("create permission prompt %q: %w", p.ID, err)
	}
	return nil
}

func (s *SQLiteStore) GetPermissionPrompt(ctx context.Context, id string) (PermissionPrompt, error) {
	var p PermissionPrompt
	var decidedAt sql.NullInt64

	err := s.db.QueryRowContext(ctx, `
		SELECT id, session_id, tool_name, payload_json, status, decided_at
		FROM permission_prompts
		WHERE id = ?
	`, id).Scan(
		&p.ID,
		&p.SessionID,
		&p.ToolName,
		&p.PayloadJSON,
		&p.Status,
		&decidedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PermissionPrompt{}, ErrNotFound
	}
	if err != nil {
		return PermissionPrompt{}, fmt.Errorf("get permission prompt %q: %w", id, err)
	}
	if decidedAt.Valid {
		ts := decidedAt.Int64
		p.DecidedAt = &ts
	}
	return p, nil
}

func (s *SQLiteStore) ListPendingPermissionPrompts(ctx context.Context, sessionID string) ([]PermissionPrompt, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, tool_name, payload_json, status, decided_at
		FROM permission_prompts
		WHERE session_id = ? AND status = 'pending'
		ORDER BY id ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list pending permission prompts for session %q: %w", sessionID, err)
	}
	defer rows.Close()

	var prompts []PermissionPrompt
	for rows.Next() {
		var p PermissionPrompt
		var decidedAt sql.NullInt64
		if err := rows.Scan(
			&p.ID,
			&p.SessionID,
			&p.ToolName,
			&p.PayloadJSON,
			&p.Status,
			&decidedAt,
		); err != nil {
			return nil, fmt.Errorf("scan permission prompt for session %q: %w", sessionID, err)
		}
		if decidedAt.Valid {
			ts := decidedAt.Int64
			p.DecidedAt = &ts
		}
		prompts = append(prompts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending permission prompts for session %q: %w", sessionID, err)
	}
	return prompts, nil
}

func (s *SQLiteStore) ResolvePermissionPrompt(ctx context.Context, id, status string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE permission_prompts
		SET status = ?, decided_at = ?
		WHERE id = ?
	`, status, now, id)
	if err != nil {
		return fmt.Errorf("resolve permission prompt %q: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("resolve permission prompt %q rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
