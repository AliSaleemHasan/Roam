package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const maxEventPayloadBytes = 256 * 1024

type truncatedEventPayload struct {
	Preview       string `json:"preview"`
	OriginalBytes int    `json:"original_bytes"`
	Truncated     bool   `json:"truncated"`
}

func (s *SQLiteStore) AppendEvents(ctx context.Context, events []Event) ([]Event, error) {
	if len(events) == 0 {
		return nil, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin append events tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	insertStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO events (session_id, seq, kind, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?)
	`)
	if err != nil {
		return nil, fmt.Errorf("prepare append events insert: %w", err)
	}
	defer insertStmt.Close()

	now := time.Now().Unix()
	out := make([]Event, len(events))
	lastEventBySession := make(map[string]int64)

	for i := range events {
		ev := events[i]
		if ev.CreatedAt == 0 {
			ev.CreatedAt = now
		}
		ev.PayloadJSON = truncateEventPayload(ev.PayloadJSON, maxEventPayloadBytes)

		res, err := insertStmt.ExecContext(ctx, ev.SessionID, ev.Seq, ev.Kind, ev.PayloadJSON, ev.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("insert event %d for session %q: %w", i, ev.SessionID, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("last insert id for session %q event %d: %w", ev.SessionID, i, err)
		}
		ev.ID = id
		out[i] = ev
		if id > lastEventBySession[ev.SessionID] {
			lastEventBySession[ev.SessionID] = id
		}
	}

	updateStmt, err := tx.PrepareContext(ctx, `
		UPDATE sessions
		SET last_event_id = MAX(last_event_id, ?)
		WHERE id = ?
	`)
	if err != nil {
		return nil, fmt.Errorf("prepare session last_event_id update: %w", err)
	}
	defer updateStmt.Close()

	for sessionID, lastID := range lastEventBySession {
		if _, err := updateStmt.ExecContext(ctx, lastID, sessionID); err != nil {
			return nil, fmt.Errorf("update last_event_id for session %q: %w", sessionID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit append events tx: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) ListEventsAfter(ctx context.Context, sessionID string, afterID int64, limit int) ([]Event, error) {
	pageLimit := normalizePageLimit(limit)

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, seq, kind, payload_json, created_at
		FROM events
		WHERE session_id = ? AND id > ?
		ORDER BY id ASC
		LIMIT ?
	`, sessionID, afterID, pageLimit)
	if err != nil {
		return nil, fmt.Errorf("list events after %d for session %q: %w", afterID, sessionID, err)
	}
	defer rows.Close()

	events := make([]Event, 0, pageLimit)
	for rows.Next() {
		var ev Event
		if err := rows.Scan(
			&ev.ID,
			&ev.SessionID,
			&ev.Seq,
			&ev.Kind,
			&ev.PayloadJSON,
			&ev.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan event for session %q: %w", sessionID, err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events for session %q: %w", sessionID, err)
	}
	return events, nil
}

func truncateEventPayload(payload string, maxBytes int) string {
	if len(payload) <= maxBytes {
		return payload
	}

	envelope := truncatedEventPayload{
		OriginalBytes: len(payload),
		Truncated:     true,
	}
	empty, _ := json.Marshal(envelope)
	budget := maxBytes - len(empty)
	if budget <= 0 {
		return string(empty)
	}

	previewLen := budget
	for previewLen > 0 {
		envelope.Preview = trimUTF8Prefix(payload, previewLen)
		encoded, err := json.Marshal(envelope)
		if err == nil && len(encoded) <= maxBytes {
			return string(encoded)
		}
		overflow := len(encoded) - maxBytes
		if overflow < 64 {
			overflow = 64
		}
		previewLen -= overflow
	}

	envelope.Preview = ""
	encoded, _ := json.Marshal(envelope)
	return string(encoded)
}
