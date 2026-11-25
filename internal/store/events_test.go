package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	maxEventPayloadBytes   = 256 * 1024
	maxCheckpointDiffBytes = 2 * 1024 * 1024
	maxCheckpointsPerSess  = 50
)

func seedProjectAndSessions(t *testing.T, ctx context.Context, s store.Store, projectID string, sessionIDs ...string) {
	t.Helper()

	if err := s.CreateProject(ctx, store.Project{
		ID:        projectID,
		Name:      projectID,
		Path:      "/ws/" + projectID,
		UpdatedAt: 1700000000,
	}); err != nil {
		t.Fatalf("CreateProject(%q): %v", projectID, err)
	}
	for _, sid := range sessionIDs {
		if err := s.CreateSession(ctx, store.Session{
			ID:        sid,
			ProjectID: projectID,
			AgentID:   "claude",
			ModelID:   "sonnet",
			Status:    "running",
			UpdatedAt: 1700000000,
		}); err != nil {
			t.Fatalf("CreateSession(%q): %v", sid, err)
		}
	}
}

func TestAppendEventsAndListEventsAfterReplayAndTruncation(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	seedProjectAndSessions(t, ctx, s, "proj-events", "sess-1", "sess-2")

	oversizePayload := `{"chunk":"` + strings.Repeat("a", maxEventPayloadBytes+8192) + `"}`
	batch := []store.Event{
		{
			SessionID:   "sess-1",
			Seq:         1,
			Kind:        "event.chunk",
			PayloadJSON: `{"chunk":"first"}`,
			CreatedAt:   1700000001,
		},
		{
			SessionID:   "sess-2",
			Seq:         1,
			Kind:        "event.chunk",
			PayloadJSON: `{"chunk":"other-session"}`,
			CreatedAt:   1700000002,
		},
		{
			SessionID:   "sess-1",
			Seq:         2,
			Kind:        "event.chunk",
			PayloadJSON: oversizePayload,
			CreatedAt:   1700000003,
		},
		{
			SessionID:   "sess-1",
			Seq:         3,
			Kind:        "event.status",
			PayloadJSON: `{"status":"completed"}`,
			CreatedAt:   1700000004,
		},
	}

	appended, err := s.AppendEvents(ctx, batch)
	if err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}
	if len(appended) != len(batch) {
		t.Fatalf("AppendEvents returned %d events, want %d", len(appended), len(batch))
	}
	for i := range appended {
		if appended[i].ID <= 0 {
			t.Fatalf("appended[%d].ID = %d, want > 0", i, appended[i].ID)
		}
		if i > 0 && appended[i].ID <= appended[i-1].ID {
			t.Fatalf("appended IDs not strictly ascending: %d <= %d", appended[i].ID, appended[i-1].ID)
		}
	}

	page1, err := s.ListEventsAfter(ctx, "sess-1", 0, 2)
	if err != nil {
		t.Fatalf("ListEventsAfter(page1): %v", err)
	}
	if len(page1) != 2 {
		t.Fatalf("ListEventsAfter(page1) len = %d, want 2", len(page1))
	}
	if page1[0].SessionID != "sess-1" || page1[1].SessionID != "sess-1" {
		t.Fatalf("ListEventsAfter returned foreign session events: %+v", page1)
	}
	if page1[0].ID >= page1[1].ID {
		t.Fatalf("ListEventsAfter(page1) IDs not strictly ascending: %d >= %d", page1[0].ID, page1[1].ID)
	}
	if page1[0].PayloadJSON != `{"chunk":"first"}` {
		t.Fatalf("normal payload = %q, want %q", page1[0].PayloadJSON, `{"chunk":"first"}`)
	}
	if len(page1[1].PayloadJSON) > maxEventPayloadBytes {
		t.Fatalf("oversize payload length = %d, want <= %d", len(page1[1].PayloadJSON), maxEventPayloadBytes)
	}
	if !strings.Contains(strings.ToLower(page1[1].PayloadJSON), "truncated") {
		t.Fatalf("truncated event payload missing explicit truncation marker: tail=%q", page1[1].PayloadJSON[max(0, len(page1[1].PayloadJSON)-80):])
	}

	page2, err := s.ListEventsAfter(ctx, "sess-1", page1[1].ID, 10)
	if err != nil {
		t.Fatalf("ListEventsAfter(page2): %v", err)
	}
	if len(page2) != 1 {
		t.Fatalf("ListEventsAfter(page2) len = %d, want 1", len(page2))
	}
	if page2[0].ID <= page1[1].ID {
		t.Fatalf("ListEventsAfter(page2) returned ID %d <= afterID %d", page2[0].ID, page1[1].ID)
	}
	if page2[0].Seq != 3 || page2[0].PayloadJSON != `{"status":"completed"}` {
		t.Fatalf("ListEventsAfter(page2)[0] = %+v, want seq=3 completed status", page2[0])
	}
}

func TestSaveCheckpointTruncationAndRetentionLimit(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	seedProjectAndSessions(t, ctx, s, "proj-cp", "sess-1", "sess-2")

	if _, err := s.LatestCheckpoint(ctx, "sess-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("LatestCheckpoint on empty session err = %v, want ErrNotFound", err)
	}

	otherCP := store.Checkpoint{
		ID:           "cp-other",
		SessionID:    "sess-2",
		StepIndex:    1,
		SummaryBrief: "other session",
		DiffPatch:    "diff --git a/a.go b/a.go",
		CreatedAt:    1700000001,
	}
	if err := s.SaveCheckpoint(ctx, otherCP); err != nil {
		t.Fatalf("SaveCheckpoint(other): %v", err)
	}

	const totalCheckpoints = 55
	oversizeDiff := strings.Repeat("+line\n", (maxCheckpointDiffBytes/6)+1000)

	for i := 1; i <= totalCheckpoints; i++ {
		diff := fmt.Sprintf("diff step %d", i)
		if i == totalCheckpoints {
			diff = oversizeDiff
		}
		cp := store.Checkpoint{
			ID:                    fmt.Sprintf("cp-%02d", i),
			SessionID:             "sess-1",
			StepIndex:             i,
			NativeSessionID:       "native-1",
			SummaryBrief:          fmt.Sprintf("summary %d", i),
			GitHeadSHA:            "deadbeef",
			DiffPatch:             diff,
			UntrackedManifestJSON: `["new.go"]`,
			FailureReason:         "TOKEN_LIMIT",
			CreatedAt:             int64(1700000100 + i),
		}
		if err := s.SaveCheckpoint(ctx, cp); err != nil {
			t.Fatalf("SaveCheckpoint(%s): %v", cp.ID, err)
		}
	}

	latest, err := s.LatestCheckpoint(ctx, "sess-1")
	if err != nil {
		t.Fatalf("LatestCheckpoint(sess-1): %v", err)
	}
	if latest.ID != "cp-55" || latest.StepIndex != totalCheckpoints || latest.FailureReason != "TOKEN_LIMIT" {
		t.Fatalf("LatestCheckpoint(sess-1) = %+v, want ID=cp-55 StepIndex=55 FailureReason=TOKEN_LIMIT", latest)
	}
	if len(latest.DiffPatch) > maxCheckpointDiffBytes {
		t.Fatalf("oversize checkpoint diff length = %d, want <= %d", len(latest.DiffPatch), maxCheckpointDiffBytes)
	}
	if !strings.Contains(strings.ToLower(latest.DiffPatch), "truncated") {
		t.Fatalf("truncated checkpoint diff missing explicit truncation marker: tail=%q", latest.DiffPatch[max(0, len(latest.DiffPatch)-80):])
	}

	rows, err := s.DB().QueryContext(ctx, `SELECT id FROM checkpoints WHERE session_id = ? ORDER BY created_at ASC`, "sess-1")
	if err != nil {
		t.Fatalf("query checkpoints for sess-1: %v", err)
	}
	defer rows.Close()

	var remainingIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan checkpoint id: %v", err)
		}
		remainingIDs = append(remainingIDs, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate checkpoint ids: %v", err)
	}
	if len(remainingIDs) != maxCheckpointsPerSess {
		t.Fatalf("sess-1 retained checkpoints = %d, want %d", len(remainingIDs), maxCheckpointsPerSess)
	}
	if slices.Contains(remainingIDs, "cp-01") || slices.Contains(remainingIDs, "cp-05") {
		t.Fatalf("oldest checkpoints were not pruned: first retained=%q", remainingIDs[0])
	}
	if remainingIDs[0] != "cp-06" || remainingIDs[len(remainingIDs)-1] != "cp-55" {
		t.Fatalf("retained checkpoint range = [%s..%s], want [cp-06..cp-55]", remainingIDs[0], remainingIDs[len(remainingIDs)-1])
	}

	gotOther, err := s.LatestCheckpoint(ctx, "sess-2")
	if err != nil {
		t.Fatalf("LatestCheckpoint(sess-2): %v", err)
	}
	if gotOther.ID != otherCP.ID {
		t.Fatalf("sess-2 checkpoint = %q, want %q", gotOther.ID, otherCP.ID)
	}
}

func TestPermissionPromptCRUDAndAuditLogAppend(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	seedProjectAndSessions(t, ctx, s, "proj-perm", "sess-1")

	dev := store.Device{
		ID:            "dev-1",
		Name:          "Phone",
		TailscaleUser: "alice@example.com",
		CookieHash:    "cookie-hash-1",
		ExpiresAt:     time.Now().Add(24 * time.Hour).Unix(),
	}
	if err := s.CreateDevice(ctx, dev); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	p1 := store.PermissionPrompt{
		ID:          "perm-1",
		SessionID:   "sess-1",
		ToolName:    "vcs.commit",
		PayloadJSON: `{"message":"fix bug"}`,
		Status:      "pending",
	}
	p2 := store.PermissionPrompt{
		ID:          "perm-2",
		SessionID:   "sess-1",
		ToolName:    "forge.create_pr",
		PayloadJSON: `{"title":"PR"}`,
		Status:      "pending",
	}
	if err := s.CreatePermissionPrompt(ctx, p1); err != nil {
		t.Fatalf("CreatePermissionPrompt(p1): %v", err)
	}
	if err := s.CreatePermissionPrompt(ctx, p2); err != nil {
		t.Fatalf("CreatePermissionPrompt(p2): %v", err)
	}

	got, err := s.GetPermissionPrompt(ctx, p1.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt(p1): %v", err)
	}
	if got.ID != p1.ID || got.ToolName != p1.ToolName || got.Status != "pending" || got.DecidedAt != nil {
		t.Fatalf("GetPermissionPrompt(p1) = %+v, want pending undecided prompt", got)
	}

	pending, err := s.ListPendingPermissionPrompts(ctx, "sess-1")
	if err != nil {
		t.Fatalf("ListPendingPermissionPrompts: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("ListPendingPermissionPrompts len = %d, want 2", len(pending))
	}

	if err := s.ResolvePermissionPrompt(ctx, p1.ID, "allow"); err != nil {
		t.Fatalf("ResolvePermissionPrompt(p1): %v", err)
	}
	resolved, err := s.GetPermissionPrompt(ctx, p1.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt(p1) after resolve: %v", err)
	}
	if resolved.Status != "allow" || resolved.DecidedAt == nil {
		t.Fatalf("resolved prompt = %+v, want status=allow and non-nil DecidedAt", resolved)
	}

	pending, err = s.ListPendingPermissionPrompts(ctx, "sess-1")
	if err != nil {
		t.Fatalf("ListPendingPermissionPrompts after resolve: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != p2.ID {
		t.Fatalf("remaining pending prompts = %+v, want only %q", pending, p2.ID)
	}

	if err := s.ResolvePermissionPrompt(ctx, "perm-missing", "deny"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ResolvePermissionPrompt(missing) err = %v, want ErrNotFound", err)
	}

	if err := s.AppendAuditLog(ctx, store.AuditLogEntry{
		DeviceID:     dev.ID,
		SessionID:    "sess-1",
		Action:       "permission.allow",
		MetadataJSON: `{"permission_id":"perm-1"}`,
		CreatedAt:    1700000500,
	}); err != nil {
		t.Fatalf("AppendAuditLog(with device): %v", err)
	}
	if err := s.AppendAuditLog(ctx, store.AuditLogEntry{
		SessionID:    "sess-1",
		Action:       "session.auto_pause",
		MetadataJSON: `{"reason":"TOKEN_LIMIT"}`,
		CreatedAt:    1700000501,
	}); err != nil {
		t.Fatalf("AppendAuditLog(system/no device): %v", err)
	}

	rows, err := s.DB().QueryContext(ctx, `SELECT device_id, session_id, action, metadata_json, created_at FROM audit_log ORDER BY id ASC`)
	if err != nil {
		t.Fatalf("query audit_log: %v", err)
	}
	defer rows.Close()

	type auditRow struct {
		deviceID  sql.NullString
		sessionID string
		action    string
		meta      string
		createdAt int64
	}
	var auditRows []auditRow
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.deviceID, &r.sessionID, &r.action, &r.meta, &r.createdAt); err != nil {
			t.Fatalf("scan audit_log: %v", err)
		}
		auditRows = append(auditRows, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit_log: %v", err)
	}
	if len(auditRows) != 2 {
		t.Fatalf("audit_log row count = %d, want 2", len(auditRows))
	}
	if !auditRows[0].deviceID.Valid || auditRows[0].deviceID.String != dev.ID || auditRows[0].action != "permission.allow" {
		t.Fatalf("audit_log[0] = %+v, want device_id=%q action=permission.allow", auditRows[0], dev.ID)
	}
	if auditRows[1].deviceID.Valid || auditRows[1].action != "session.auto_pause" {
		t.Fatalf("audit_log[1] = %+v, want NULL device_id and action=session.auto_pause", auditRows[1])
	}
}

func TestIdempotencyKeysAndPruneExpired(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Unix(1700001000, 0)
	dev := store.Device{
		ID:            "dev-idem",
		Name:          "Phone",
		TailscaleUser: "alice@example.com",
		CookieHash:    "cookie-idem",
		ExpiresAt:     now.Add(24 * time.Hour).Unix(),
	}
	if err := s.CreateDevice(ctx, dev); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	expiredKey := store.IdempotencyKey{
		Key:          "idem-expired",
		DeviceID:     dev.ID,
		Route:        "POST /api/v1/sessions",
		StatusCode:   201,
		ResponseJSON: `{"id":"sess-old"}`,
		ExpiresAt:    now.Add(-1 * time.Minute).Unix(),
	}
	activeKey := store.IdempotencyKey{
		Key:          "idem-active",
		DeviceID:     dev.ID,
		Route:        "POST /api/v1/sessions",
		StatusCode:   201,
		ResponseJSON: `{"id":"sess-new"}`,
		ExpiresAt:    now.Add(24 * time.Hour).Unix(),
	}
	if err := s.PutIdempotencyKey(ctx, expiredKey); err != nil {
		t.Fatalf("PutIdempotencyKey(expired): %v", err)
	}
	if err := s.PutIdempotencyKey(ctx, activeKey); err != nil {
		t.Fatalf("PutIdempotencyKey(active): %v", err)
	}

	if err := s.CreatePairingToken(ctx, store.PairingToken{
		TokenHash: "tok-expired",
		ExpiresAt: now.Add(-1 * time.Minute).Unix(),
	}); err != nil {
		t.Fatalf("CreatePairingToken(expired): %v", err)
	}
	if err := s.CreatePairingToken(ctx, store.PairingToken{
		TokenHash: "tok-active",
		ExpiresAt: now.Add(5 * time.Minute).Unix(),
	}); err != nil {
		t.Fatalf("CreatePairingToken(active): %v", err)
	}

	gotActive, err := s.GetIdempotencyKey(ctx, activeKey.Key)
	if err != nil {
		t.Fatalf("GetIdempotencyKey(active): %v", err)
	}
	if gotActive != activeKey {
		t.Fatalf("GetIdempotencyKey(active) = %+v, want %+v", gotActive, activeKey)
	}
	if _, err := s.GetIdempotencyKey(ctx, "idem-missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetIdempotencyKey(missing) err = %v, want ErrNotFound", err)
	}

	if err := s.PruneExpired(ctx, now); err != nil {
		t.Fatalf("PruneExpired: %v", err)
	}

	var tokenCount int
	if err := s.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM pairing_tokens`).Scan(&tokenCount); err != nil {
		t.Fatalf("count pairing_tokens: %v", err)
	}
	if tokenCount != 1 {
		t.Fatalf("pairing_tokens count after prune = %d, want 1", tokenCount)
	}
	var remainingToken string
	if err := s.DB().QueryRowContext(ctx, `SELECT token_hash FROM pairing_tokens`).Scan(&remainingToken); err != nil {
		t.Fatalf("select remaining pairing_token: %v", err)
	}
	if remainingToken != "tok-active" {
		t.Fatalf("remaining pairing_token = %q, want %q", remainingToken, "tok-active")
	}

	var idemCount int
	if err := s.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM idempotency_keys`).Scan(&idemCount); err != nil {
		t.Fatalf("count idempotency_keys: %v", err)
	}
	if idemCount != 1 {
		t.Fatalf("idempotency_keys count after prune = %d, want 1", idemCount)
	}

	if _, err := s.GetIdempotencyKey(ctx, expiredKey.Key); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetIdempotencyKey(expired) after prune err = %v, want ErrNotFound", err)
	}
	gotAfterPrune, err := s.GetIdempotencyKey(ctx, activeKey.Key)
	if err != nil {
		t.Fatalf("GetIdempotencyKey(active) after prune: %v", err)
	}
	if gotAfterPrune != activeKey {
		t.Fatalf("GetIdempotencyKey(active) after prune = %+v, want %+v", gotAfterPrune, activeKey)
	}
}
