package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/store"
)

func openTestStore(t *testing.T) store.Store {
	t.Helper()

	s, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("store.Open(:memory:): %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return s
}

func TestOwnerLockSetOnce(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	owner, err := s.GetOwner(ctx)
	if err != nil {
		t.Fatalf("GetOwner on fresh store: %v", err)
	}
	if owner != "" {
		t.Fatalf("initial owner = %q, want empty string", owner)
	}

	set, err := s.SetOwnerIfEmpty(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("SetOwnerIfEmpty first call: %v", err)
	}
	if !set {
		t.Fatal("SetOwnerIfEmpty first call = false, want true")
	}

	owner, err = s.GetOwner(ctx)
	if err != nil {
		t.Fatalf("GetOwner after set: %v", err)
	}
	if owner != "alice@example.com" {
		t.Fatalf("owner = %q, want %q", owner, "alice@example.com")
	}

	set, err = s.SetOwnerIfEmpty(ctx, "bob@example.com")
	if err != nil {
		t.Fatalf("SetOwnerIfEmpty second call: %v", err)
	}
	if set {
		t.Fatal("SetOwnerIfEmpty second call = true, want false when owner already locked")
	}

	owner, err = s.GetOwner(ctx)
	if err != nil {
		t.Fatalf("GetOwner after second call: %v", err)
	}
	if owner != "alice@example.com" {
		t.Fatalf("owner = %q after second SetOwnerIfEmpty, want %q", owner, "alice@example.com")
	}
}

func TestProjectCRUDAndPathRelocationPreservesSessions(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	want := store.Project{
		ID:          "proj-roam",
		Name:        "roam",
		Path:        "/workspace/old/roam",
		VCSType:     "git",
		ForgeType:   "github",
		ForgeRemote: "origin",
		UpdatedAt:   1700000100,
	}
	if err := s.CreateProject(ctx, want); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	got, err := s.GetProject(ctx, want.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got != want {
		t.Fatalf("GetProject = %+v, want %+v", got, want)
	}

	sessA := store.Session{
		ID:              "sess-1",
		ProjectID:       want.ID,
		AgentID:         "claude",
		ModelID:         "sonnet",
		WorktreePath:    "/workspace/old/roam/.wt/1",
		Branch:          "feat/one",
		Status:          "running",
		NativeSessionID: "native-1",
		LastEventID:     10,
		UpdatedAt:       1700000200,
	}
	sessB := store.Session{
		ID:           "sess-2",
		ProjectID:    want.ID,
		AgentID:      "codex",
		ModelID:      "gpt-5",
		WorktreePath: "/workspace/old/roam/.wt/2",
		Branch:       "feat/two",
		Status:       "paused_resumable",
		UpdatedAt:    1700000300,
	}
	if err := s.CreateSession(ctx, sessA); err != nil {
		t.Fatalf("CreateSession sessA: %v", err)
	}
	if err := s.CreateSession(ctx, sessB); err != nil {
		t.Fatalf("CreateSession sessB: %v", err)
	}

	newPath := "/workspace/relocated/roam"
	if err := s.UpdateProjectPath(ctx, want.ID, newPath); err != nil {
		t.Fatalf("UpdateProjectPath: %v", err)
	}

	relocated, err := s.GetProject(ctx, want.ID)
	if err != nil {
		t.Fatalf("GetProject after relocate: %v", err)
	}
	if relocated.Path != newPath {
		t.Fatalf("relocated project path = %q, want %q", relocated.Path, newPath)
	}

	for _, id := range []string{sessA.ID, sessB.ID} {
		sess, err := s.GetSession(ctx, id)
		if err != nil {
			t.Fatalf("GetSession(%q) after project path update: %v", id, err)
		}
		if sess.ProjectID != want.ID {
			t.Fatalf("session %q project_id = %q, want %q", id, sess.ProjectID, want.ID)
		}
	}
}

func TestListProjectsKeysetPagination(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	seed := []store.Project{
		{ID: "proj-a", Name: "alpha", Path: "/ws/a", UpdatedAt: 100},
		{ID: "proj-b", Name: "beta", Path: "/ws/b", UpdatedAt: 200},
		{ID: "proj-c", Name: "gamma", Path: "/ws/c", UpdatedAt: 200},
		{ID: "proj-d", Name: "delta", Path: "/ws/d", UpdatedAt: 200},
		{ID: "proj-e", Name: "epsilon", Path: "/ws/e", UpdatedAt: 300},
	}
	for _, p := range seed {
		if err := s.CreateProject(ctx, p); err != nil {
			t.Fatalf("CreateProject(%q): %v", p.ID, err)
		}
	}

	var gotIDs []string
	cursor := ""
	for page := 0; page < 10; page++ {
		items, nextCursor, err := s.ListProjects(ctx, cursor, 2)
		if err != nil {
			t.Fatalf("ListProjects(cursor=%q): %v", cursor, err)
		}
		for _, item := range items {
			gotIDs = append(gotIDs, item.ID)
		}
		if nextCursor == "" {
			break
		}
		cursor = nextCursor
	}

	wantOrder := []string{"proj-e", "proj-d", "proj-c", "proj-b", "proj-a"}
	if !slices.Equal(gotIDs, wantOrder) {
		t.Fatalf("ListProjects paginated order = %v, want %v", gotIDs, wantOrder)
	}
}

func TestSessionCRUDFilterAndKeysetPagination(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	for _, p := range []store.Project{
		{ID: "proj-1", Name: "one", Path: "/ws/one", UpdatedAt: 100},
		{ID: "proj-2", Name: "two", Path: "/ws/two", UpdatedAt: 100},
	} {
		if err := s.CreateProject(ctx, p); err != nil {
			t.Fatalf("CreateProject(%q): %v", p.ID, err)
		}
	}

	seed := []store.Session{
		{ID: "s-1", ProjectID: "proj-1", AgentID: "claude", ModelID: "sonnet", Status: "running", UpdatedAt: 100},
		{ID: "s-2", ProjectID: "proj-1", AgentID: "claude", ModelID: "sonnet", Status: "running", UpdatedAt: 200},
		{ID: "s-3", ProjectID: "proj-1", AgentID: "codex", ModelID: "gpt-5", Status: "running", UpdatedAt: 200},
		{ID: "s-4", ProjectID: "proj-1", AgentID: "gemini", ModelID: "pro", Status: "completed", UpdatedAt: 300},
		{ID: "s-5", ProjectID: "proj-2", AgentID: "claude", ModelID: "sonnet", Status: "running", UpdatedAt: 400},
	}
	for _, sess := range seed {
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatalf("CreateSession(%q): %v", sess.ID, err)
		}
	}

	if err := s.UpdateSessionStatus(ctx, "s-1", "paused_resumable"); err != nil {
		t.Fatalf("UpdateSessionStatus: %v", err)
	}
	updated, err := s.GetSession(ctx, "s-1")
	if err != nil {
		t.Fatalf("GetSession(s-1): %v", err)
	}
	if updated.Status != "paused_resumable" {
		t.Fatalf("s-1 status = %q, want %q", updated.Status, "paused_resumable")
	}

	filtered, nextCursor, err := s.ListSessions(ctx, store.SessionFilter{
		ProjectID: "proj-1",
		Status:    "running",
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("ListSessions filtered: %v", err)
	}
	if nextCursor != "" {
		t.Fatalf("filtered nextCursor = %q, want empty", nextCursor)
	}
	var filteredIDs []string
	for _, item := range filtered {
		filteredIDs = append(filteredIDs, item.ID)
	}
	wantFiltered := []string{"s-3", "s-2"}
	if !slices.Equal(filteredIDs, wantFiltered) {
		t.Fatalf("filtered sessions = %v, want %v", filteredIDs, wantFiltered)
	}

	var pagedIDs []string
	cursor := ""
	for page := 0; page < 10; page++ {
		items, next, err := s.ListSessions(ctx, store.SessionFilter{
			ProjectID: "proj-1",
			Cursor:    cursor,
			Limit:     2,
		})
		if err != nil {
			t.Fatalf("ListSessions page(cursor=%q): %v", cursor, err)
		}
		for _, item := range items {
			pagedIDs = append(pagedIDs, item.ID)
		}
		if next == "" {
			break
		}
		cursor = next
	}

	// s-1 was updated via UpdateSessionStatus so its updated_at is >= now (after 300),
	// or if unchanged, still deterministic. Verify all 4 proj-1 sessions appear once without duplicates.
	if len(pagedIDs) != 4 {
		t.Fatalf("paginated proj-1 sessions count = %d (%v), want 4", len(pagedIDs), pagedIDs)
	}
	seen := make(map[string]bool, len(pagedIDs))
	for _, id := range pagedIDs {
		if seen[id] {
			t.Fatalf("duplicate session %q in paginated result %v", id, pagedIDs)
		}
		seen[id] = true
	}
	for _, wantID := range []string{"s-1", "s-2", "s-3", "s-4"} {
		if !seen[wantID] {
			t.Fatalf("missing session %q in paginated result %v", wantID, pagedIDs)
		}
	}
	idx3 := slices.Index(pagedIDs, "s-3")
	idx2 := slices.Index(pagedIDs, "s-2")
	if idx3 > idx2 {
		t.Fatalf("tied UpdatedAt sessions out of descending ID order: %v", pagedIDs)
	}
}

func TestPairingTokenAtomicConcurrentConsumeAndExpiry(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Now()

	if err := s.CreatePairingToken(ctx, store.PairingToken{
		TokenHash: "expired-hash",
		ExpiresAt: now.Add(-1 * time.Minute).Unix(),
	}); err != nil {
		t.Fatalf("CreatePairingToken(expired): %v", err)
	}
	if err := s.ConsumePairingToken(ctx, "expired-hash"); !errors.Is(err, store.ErrTokenInvalid) {
		t.Fatalf("ConsumePairingToken(expired) err = %v, want ErrTokenInvalid", err)
	}

	if err := s.ConsumePairingToken(ctx, "missing-hash"); !errors.Is(err, store.ErrTokenInvalid) {
		t.Fatalf("ConsumePairingToken(missing) err = %v, want ErrTokenInvalid", err)
	}

	if err := s.CreatePairingToken(ctx, store.PairingToken{
		TokenHash: "valid-hash",
		ExpiresAt: now.Add(5 * time.Minute).Unix(),
	}); err != nil {
		t.Fatalf("CreatePairingToken(valid): %v", err)
	}

	const workers = 16
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			<-start
			results <- s.ConsumePairingToken(ctx, "valid-hash")
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var successes, invalidCount int
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, store.ErrTokenInvalid):
			invalidCount++
		default:
			t.Fatalf("unexpected ConsumePairingToken error: %v", err)
		}
	}

	if successes != 1 {
		t.Fatalf("concurrent ConsumePairingToken successes = %d, want 1", successes)
	}
	if invalidCount != workers-1 {
		t.Fatalf("concurrent ConsumePairingToken ErrTokenInvalid = %d, want %d", invalidCount, workers-1)
	}

	if err := s.ConsumePairingToken(ctx, "valid-hash"); !errors.Is(err, store.ErrTokenInvalid) {
		t.Fatalf("second ConsumePairingToken after burn err = %v, want ErrTokenInvalid", err)
	}
}

func TestDeviceLifecycleRevocationAndExpiry(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Now()
	active := store.Device{
		ID:            "dev-active",
		Name:          "Pixel 9",
		TailscaleUser: "alice@example.com",
		CookieHash:    "cookie-active-hash",
		ExpiresAt:     now.Add(24 * time.Hour).Unix(),
	}
	expired := store.Device{
		ID:            "dev-expired",
		Name:          "Old Phone",
		TailscaleUser: "alice@example.com",
		CookieHash:    "cookie-expired-hash",
		ExpiresAt:     now.Add(-1 * time.Hour).Unix(),
	}

	if err := s.CreateDevice(ctx, active); err != nil {
		t.Fatalf("CreateDevice(active): %v", err)
	}
	if err := s.CreateDevice(ctx, expired); err != nil {
		t.Fatalf("CreateDevice(expired): %v", err)
	}

	got, err := s.GetDeviceByCookieHash(ctx, active.CookieHash)
	if err != nil {
		t.Fatalf("GetDeviceByCookieHash(active): %v", err)
	}
	if got.ID != active.ID || got.Name != active.Name || got.TailscaleUser != active.TailscaleUser || got.RevokedAt != nil {
		t.Fatalf("GetDeviceByCookieHash(active) = %+v, want %+v", got, active)
	}

	if _, err := s.GetDeviceByCookieHash(ctx, expired.CookieHash); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetDeviceByCookieHash(expired) err = %v, want ErrNotFound", err)
	}

	devices, err := s.ListDevices(ctx)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("ListDevices count = %d, want 2", len(devices))
	}

	if err := s.RevokeDevice(ctx, active.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}

	if _, err := s.GetDeviceByCookieHash(ctx, active.CookieHash); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetDeviceByCookieHash(revoked) err = %v, want ErrNotFound", err)
	}

	devices, err = s.ListDevices(ctx)
	if err != nil {
		t.Fatalf("ListDevices after revoke: %v", err)
	}
	var foundRevoked bool
	for _, d := range devices {
		if d.ID == active.ID {
			foundRevoked = d.RevokedAt != nil
		}
	}
	if !foundRevoked {
		t.Fatalf("ListDevices did not record RevokedAt for %q", active.ID)
	}
}
