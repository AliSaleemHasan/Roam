package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	maxCheckpointDiffBytes = 2 * 1024 * 1024
	maxCheckpointsPerSess  = 50
	diffTruncationMarker   = "\n... [diff truncated]\n"
)

func (s *SQLiteStore) SaveCheckpoint(ctx context.Context, cp Checkpoint) error {
	if cp.CreatedAt == 0 {
		cp.CreatedAt = time.Now().Unix()
	}
	cp.DiffPatch = truncateDiffPatch(cp.DiffPatch, maxCheckpointDiffBytes)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save checkpoint tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO checkpoints (
			id, session_id, step_index, native_session_id, summary_brief,
			git_head_sha, diff_patch, untracked_manifest_json, failure_reason, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		cp.ID,
		cp.SessionID,
		cp.StepIndex,
		cp.NativeSessionID,
		cp.SummaryBrief,
		cp.GitHeadSHA,
		cp.DiffPatch,
		cp.UntrackedManifestJSON,
		cp.FailureReason,
		cp.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert checkpoint %q: %w", cp.ID, err)
	}

	_, err = tx.ExecContext(ctx, `
		DELETE FROM checkpoints
		WHERE session_id = ?
		  AND id NOT IN (
			SELECT id
			FROM checkpoints
			WHERE session_id = ?
			ORDER BY created_at DESC, step_index DESC, id DESC
			LIMIT ?
		  )
	`, cp.SessionID, cp.SessionID, maxCheckpointsPerSess)
	if err != nil {
		return fmt.Errorf("prune checkpoints for session %q: %w", cp.SessionID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save checkpoint tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) LatestCheckpoint(ctx context.Context, sessionID string) (Checkpoint, error) {
	var cp Checkpoint
	err := s.db.QueryRowContext(ctx, `
		SELECT
			id, session_id, step_index, native_session_id, summary_brief,
			git_head_sha, diff_patch, untracked_manifest_json, failure_reason, created_at
		FROM checkpoints
		WHERE session_id = ?
		ORDER BY created_at DESC, step_index DESC, id DESC
		LIMIT 1
	`, sessionID).Scan(
		&cp.ID,
		&cp.SessionID,
		&cp.StepIndex,
		&cp.NativeSessionID,
		&cp.SummaryBrief,
		&cp.GitHeadSHA,
		&cp.DiffPatch,
		&cp.UntrackedManifestJSON,
		&cp.FailureReason,
		&cp.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Checkpoint{}, ErrNotFound
	}
	if err != nil {
		return Checkpoint{}, fmt.Errorf("latest checkpoint for session %q: %w", sessionID, err)
	}
	return cp, nil
}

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

func (s *SQLiteStore) AppendAuditLog(ctx context.Context, entry AuditLogEntry) error {
	if entry.MetadataJSON == "" {
		entry.MetadataJSON = "{}"
	}
	if entry.CreatedAt == 0 {
		entry.CreatedAt = time.Now().Unix()
	}

	var deviceID sql.NullString
	if entry.DeviceID != "" {
		deviceID = sql.NullString{String: entry.DeviceID, Valid: true}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_log (device_id, session_id, action, metadata_json, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, deviceID, entry.SessionID, entry.Action, entry.MetadataJSON, entry.CreatedAt)
	if err != nil {
		return fmt.Errorf("append audit log %q: %w", entry.Action, err)
	}
	return nil
}

func truncateDiffPatch(diff string, maxBytes int) string {
	if len(diff) <= maxBytes {
		return diff
	}
	budget := maxBytes - len(diffTruncationMarker)
	if budget <= 0 {
		return diffTruncationMarker[:maxBytes]
	}
	return trimUTF8Prefix(diff, budget) + diffTruncationMarker
}
