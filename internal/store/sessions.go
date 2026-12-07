package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *SQLiteStore) CreateSession(ctx context.Context, sess Session) error {
	if sess.UpdatedAt == 0 {
		sess.UpdatedAt = time.Now().Unix()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (
			id, project_id, agent_id, model_id, worktree_path,
			branch, status, native_session_id, last_event_id, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		sess.ID,
		sess.ProjectID,
		sess.AgentID,
		sess.ModelID,
		sess.WorktreePath,
		sess.Branch,
		sess.Status,
		sess.NativeSessionID,
		sess.LastEventID,
		sess.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create session %q: %w", sess.ID, err)
	}
	return nil
}

func (s *SQLiteStore) GetSession(ctx context.Context, id string) (Session, error) {
	var sess Session
	err := s.db.QueryRowContext(ctx, `
		SELECT
			id, project_id, agent_id, model_id, worktree_path,
			branch, status, native_session_id, last_event_id, updated_at
		FROM sessions
		WHERE id = ?
	`, id).Scan(
		&sess.ID,
		&sess.ProjectID,
		&sess.AgentID,
		&sess.ModelID,
		&sess.WorktreePath,
		&sess.Branch,
		&sess.Status,
		&sess.NativeSessionID,
		&sess.LastEventID,
		&sess.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("get session %q: %w", id, err)
	}
	return sess, nil
}

func (s *SQLiteStore) DeleteSession(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete session %q: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete session %q rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateSessionStatus(ctx context.Context, id, status string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET status = ?, updated_at = ?
		WHERE id = ?
	`, status, now, id)
	if err != nil {
		return fmt.Errorf("update session %q status: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update session %q status rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateSessionAgent(ctx context.Context, id, agentID, modelID, nativeSessionID string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET agent_id = ?, model_id = ?, native_session_id = ?, updated_at = ?
		WHERE id = ?
	`, agentID, modelID, nativeSessionID, now, id)
	if err != nil {
		return fmt.Errorf("update session %q agent: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update session %q agent rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ListSessions(ctx context.Context, filter SessionFilter) ([]Session, string, error) {
	pageLimit := normalizePageLimit(filter.Limit)

	var clauses []string
	args := make([]any, 0, 5)

	if filter.ProjectID != "" {
		clauses = append(clauses, "project_id = ?")
		args = append(args, filter.ProjectID)
	}
	if filter.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.Cursor != "" {
		cursorTS, cursorID, err := decodeKeysetCursor(filter.Cursor)
		if err != nil {
			return nil, "", err
		}
		clauses = append(clauses, "(updated_at, id) < (?, ?)")
		args = append(args, cursorTS, cursorID)
	}

	query := `
		SELECT
			id, project_id, agent_id, model_id, worktree_path,
			branch, status, native_session_id, last_event_id, updated_at
		FROM sessions
	`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY updated_at DESC, id DESC LIMIT ?"
	args = append(args, pageLimit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]Session, 0, pageLimit)
	for rows.Next() {
		var sess Session
		if err := rows.Scan(
			&sess.ID,
			&sess.ProjectID,
			&sess.AgentID,
			&sess.ModelID,
			&sess.WorktreePath,
			&sess.Branch,
			&sess.Status,
			&sess.NativeSessionID,
			&sess.LastEventID,
			&sess.UpdatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate sessions: %w", err)
	}

	var nextCursor string
	if len(sessions) > pageLimit {
		sessions = sessions[:pageLimit]
		last := sessions[pageLimit-1]
		nextCursor = encodeKeysetCursor(last.UpdatedAt, last.ID)
	}
	return sessions, nextCursor, nil
}
