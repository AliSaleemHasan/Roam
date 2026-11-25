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
