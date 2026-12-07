package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

const couldNotStopDetail = "Could not stop this session."

// errPauseRefused is the provider sentinel a failed pause must not echo.
var errPauseRefused = errors.New("provider: pause refused")

func TestStopRunningSessionWithoutCheckpoint(t *testing.T) {
	const (
		projectID = "proj-stop-gone"
		sessionID = "sess-stop-gone"
	)
	h := newHandlerHarness(t, &fakeGit{})
	// Stored as running, with no live agent and no checkpoint row.
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      "Stop gone",
		Path:      mkdirUnder(t, h.root, "stop-gone"),
		UpdatedAt: 11,
	})
	mustSeedSession(t, h.fx.store, store.Session{
		ID:        sessionID,
		ProjectID: projectID,
		AgentID:   "agt",
		ModelID:   "m1",
		Status:    string(agent.StateRunning),
		UpdatedAt: 11,
	})

	before := getStoredSession(t, h, sessionID)
	if before.status != string(agent.StateRunning) || before.checkpointID != "" {
		t.Fatalf("setup session = status %q checkpoint %q, want running and no checkpoint", before.status, before.checkpointID)
	}

	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/"+sessionID+"/stop", "")
	gotID, gotStatus, gotCheckpoint := decodeStopOK(t, rec)
	if gotID != sessionID || gotStatus != string(agent.StatePausedResumable) || gotCheckpoint != "" {
		t.Fatalf("stop = session_id %q status %q checkpoint_id %q, want %s paused_resumable checkpoint_id \"\"", gotID, gotStatus, gotCheckpoint, sessionID)
	}

	after := getStoredSession(t, h, sessionID)
	if after.status != string(agent.StatePausedResumable) || after.checkpointID != "" {
		t.Fatalf("stored session after stop = status %q checkpoint %q, want paused_resumable and no checkpoint", after.status, after.checkpointID)
	}
}

func TestStopWhenProviderCannotPause(t *testing.T) {
	const (
		projectID = "proj-stop-refuse"
		sessionID = "sess-stop-refuse"
	)
	h := newStopHarness(t, newPauseRefusingProvider())
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      "Stop refuse",
		Path:      mkdirUnder(t, h.root, "stop-refuse"),
		UpdatedAt: 12,
	})
	startSession(t, h.eng, projectID, sessionID, "agt", "m1", "stay running")

	before := getStoredSession(t, h, sessionID)
	if before.status != string(agent.StateRunning) {
		t.Fatalf("setup session status = %q, want running", before.status)
	}

	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/"+sessionID+"/stop", "")
	failures := stopProblemMismatches(rec)

	after := getStoredSession(t, h, sessionID)
	if after.status != string(agent.StateRunning) {
		failures = append(failures, fmt.Sprintf("session status after stop = %q, want running", after.status))
	}
	if len(failures) > 0 {
		t.Fatalf("provider pause failure:\n%s", strings.Join(failures, "\n"))
	}
}

func TestStopAlreadyPausedSessionDoesNotRequireCheckpoint(t *testing.T) {
	const (
		projectID = "proj-stop-paused"
		sessionID = "sess-stop-paused"
	)
	h := newHandlerHarness(t, &fakeGit{})
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      "Stop paused",
		Path:      mkdirUnder(t, h.root, "stop-paused"),
		UpdatedAt: 13,
	})
	startSession(t, h.eng, projectID, sessionID, "agt", "m1", "already paused")
	pauseLiveSession(t, h.eng, h.provider, sessionID)

	before := getStoredSession(t, h, sessionID)
	if before.status != string(agent.StatePausedResumable) || before.checkpointID != "" {
		t.Fatalf("setup session = status %q checkpoint %q, want paused_resumable and no checkpoint", before.status, before.checkpointID)
	}

	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/"+sessionID+"/stop", "")
	gotID, gotStatus, gotCheckpoint := decodeStopOK(t, rec)
	if gotID != sessionID || gotStatus != string(agent.StatePausedResumable) || gotCheckpoint != "" {
		t.Fatalf("stop = session_id %q status %q checkpoint_id %q, want %s paused_resumable checkpoint_id \"\"", gotID, gotStatus, gotCheckpoint, sessionID)
	}

	after := getStoredSession(t, h, sessionID)
	if after.status != string(agent.StatePausedResumable) || after.checkpointID != "" {
		t.Fatalf("stored session after stop = status %q checkpoint %q, want paused_resumable and no new checkpoint", after.status, after.checkpointID)
	}
}

func newStopHarness(t *testing.T, provider agent.AgentProvider) *handlerHarness {
	t.Helper()
	root := t.TempDir()
	outside := t.TempDir()
	h := &handlerHarness{t: t, root: root, outside: outside}
	var eng *session.SessionEngine
	h.fx = newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		eng = session.NewSessionEngine(session.EngineConfig{
			Store:     cfg.Store,
			Worktrees: vcs.NewWorktreeManager(t.TempDir()),
			Leases:    vcs.NewWriterLease(),
			Providers: map[string]agent.AgentProvider{
				"agt": provider,
			},
			FlushInterval: session.DefaultFlushInterval,
		})
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          cfg.Store,
				Engine:         eng,
				WorkspaceRoots: []string{root},
				Git:            &fakeGit{},
			})
		}
	})
	h.eng = eng
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	h.fx.pairDevice(t)
	return h
}

type storedSessionView struct {
	status       string
	checkpointID string
}

func getStoredSession(t *testing.T, h *handlerHarness, id string) storedSessionView {
	t.Helper()
	rec := h.request(http.MethodGet, "/api/v1/sessions/"+id, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/sessions/%s status = %d, want 200 (body: %s)", id, rec.Code, rec.Body.String())
	}
	var decoded struct {
		Session struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"session"`
		LatestCheckpoint *struct {
			ID string `json:"id"`
		} `json:"latest_checkpoint"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("GET session json: %v (body: %s)", err, rec.Body.String())
	}
	if decoded.Session.ID != id {
		t.Fatalf("GET session id = %q, want %q (body: %s)", decoded.Session.ID, id, rec.Body.String())
	}
	view := storedSessionView{status: decoded.Session.Status}
	if decoded.LatestCheckpoint != nil {
		view.checkpointID = decoded.LatestCheckpoint.ID
	}
	return view
}

func decodeStopOK(t *testing.T, rec *httptest.ResponseRecorder) (string, string, string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("POST stop status = %d, want 200 with paused_resumable and checkpoint_id \"\" (body: %s)", rec.Code, body)
	}
	contentType := rec.Header().Get("Content-Type")
	if !strings.Contains(contentType, "application/json") || strings.Contains(contentType, "problem+json") {
		t.Fatalf("POST stop Content-Type = %q, want application/json (body: %s)", contentType, body)
	}
	var decoded struct {
		SessionID    string  `json:"session_id"`
		Status       string  `json:"status"`
		CheckpointID *string `json:"checkpoint_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("POST stop json: %v (body: %s)", err, body)
	}
	if decoded.CheckpointID == nil {
		t.Fatalf("POST stop body missing checkpoint_id: %s", body)
	}
	for _, raw := range []string{"store: not found", "command failed", "pause refused"} {
		if strings.Contains(body, raw) {
			t.Fatalf("POST stop response contains a raw Go error %q: %s", raw, body)
		}
	}
	return decoded.SessionID, decoded.Status, *decoded.CheckpointID
}

func stopProblemMismatches(rec *httptest.ResponseRecorder) []string {
	body := rec.Body.String()
	var failures []string
	contentType := rec.Header().Get("Content-Type")
	if rec.Code < 400 || !strings.HasPrefix(contentType, "application/problem+json") {
		failures = append(failures, fmt.Sprintf("status = %d Content-Type = %q, want a problem+json error (body: %s)", rec.Code, contentType, body))
	}
	var problem struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		failures = append(failures, fmt.Sprintf("problem json: %v (body: %s)", err, body))
		return failures
	}
	if problem.Detail != couldNotStopDetail {
		failures = append(failures, fmt.Sprintf("detail = %q, want %q", problem.Detail, couldNotStopDetail))
	}
	if strings.Contains(problem.Detail, "command failed") || strings.Contains(problem.Detail, "pause refused") {
		failures = append(failures, fmt.Sprintf("detail contains a raw Go error: %q", problem.Detail))
	}
	if strings.Contains(body, "command failed") || strings.Contains(body, "pause refused") {
		failures = append(failures, fmt.Sprintf("response contains a raw Go error: %s", body))
	}
	return failures
}

type pauseRefusingSession struct {
	events chan agent.AgentEvent
	closed bool
}

type pauseRefusingProvider struct {
	mu       sync.Mutex
	sessions map[string]*pauseRefusingSession
}

func newPauseRefusingProvider() *pauseRefusingProvider {
	return &pauseRefusingProvider{sessions: make(map[string]*pauseRefusingSession)}
}

func (p *pauseRefusingProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs := &pauseRefusingSession{events: make(chan agent.AgentEvent, 4)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          fs.events,
	}, nil
}

func (p *pauseRefusingProvider) SendInput(context.Context, string, agent.Input) error {
	return nil
}

func (p *pauseRefusingProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs := &pauseRefusingSession{events: make(chan agent.AgentEvent, 4)}
	p.sessions[req.SessionID] = fs
	native := req.NativeSessionID
	if native == "" {
		native = "native-" + req.SessionID
	}
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: native,
		Events:          fs.events,
	}, nil
}

func (p *pauseRefusingProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *pauseRefusingProvider) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	fs, ok := p.sessions[sessionID]
	if ok && !fs.closed {
		fs.closed = true
		close(fs.events)
	}
	p.mu.Unlock()
	return fmt.Errorf("command failed: %w", errPauseRefused)
}
