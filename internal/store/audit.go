package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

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
