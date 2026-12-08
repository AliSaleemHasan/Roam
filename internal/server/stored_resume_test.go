package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

func TestStoredResumeHTTPUnknownSessionIsNotFound(t *testing.T) {
	h := newStoredResumeHTTP(t, newResumeHTTPProvider(nil))
	rec := h.postResume("/api/v1/sessions/missing-session/resume", `{}`)
	detail := problemDetail(t, rec)
	if rec.Code != http.StatusNotFound || detail != "session: not found" {
		t.Fatalf("status = %d detail = %q, want 404 %q", rec.Code, detail, "session: not found")
	}
}

func TestStoredResumeHTTPSuccessIsAcceptedAndRunning(t *testing.T) {
	provider := newResumeHTTPProvider(nil)
	h := newStoredResumeHTTP(t, provider)
	worktree := filepath.Join(h.project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	const sessionID = "sess-http-ok"
	const nativeID = "native-http-ok"
	h.insertSession(t, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         "agy",
		ModelID:         "m1",
		WorktreePath:    worktree,
		Status:          string(agent.StatePausedResumable),
		NativeSessionID: nativeID,
	})
	rec := h.postResume("/api/v1/sessions/"+sessionID+"/resume", `{"override_prompt":"continue"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Session struct {
			ID              string `json:"id"`
			Status          string `json:"status"`
			NativeSessionID string `json:"native_session_id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode resume body: %v; body %s", err, rec.Body.String())
	}
	if body.Session.ID != sessionID || body.Session.Status != string(agent.StateRunning) || body.Session.NativeSessionID != nativeID {
		t.Fatalf("session = id %q status %q native %q, want %s running %s", body.Session.ID, body.Session.Status, body.Session.NativeSessionID, sessionID, nativeID)
	}
}

func TestStoredResumeHTTPUnknownAgentSaysConnectOrSwitch(t *testing.T) {
	h := newStoredResumeHTTP(t, newResumeHTTPProvider(nil))
	worktree := filepath.Join(h.project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	const sessionID = "sess-http-agent"
	h.insertSession(t, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         "missing-agent",
		ModelID:         "m1",
		WorktreePath:    worktree,
		Status:          string(agent.StatePausedResumable),
		NativeSessionID: "native-missing-agent",
	})
	rec := h.postResume("/api/v1/sessions/"+sessionID+"/resume", `{}`)
	detail := problemDetail(t, rec)
	const want = `The agent "missing-agent" is not connected. Connect it, or switch model.`
	if rec.Code != http.StatusBadRequest || detail != want {
		t.Fatalf("status = %d detail = %q, want 400 %q", rec.Code, detail, want)
	}
}

func TestStoredResumeHTTPMissingOrOutsideFolderSaysStartNew(t *testing.T) {
	const want = "The session folder is missing. Start a new session."

	t.Run("missing directory", func(t *testing.T) {
		provider := newResumeHTTPProvider(nil)
		h := newStoredResumeHTTP(t, provider)
		missing := filepath.Join(h.project, "missing-folder")
		const sessionID = "sess-http-missing"
		h.insertSession(t, store.Session{
			ID:              sessionID,
			ProjectID:       "proj-http",
			AgentID:         "agy",
			ModelID:         "m1",
			WorktreePath:    missing,
			Status:          string(agent.StateFailed),
			NativeSessionID: "native-missing",
		})
		rec := h.postResume("/api/v1/sessions/"+sessionID+"/resume", `{}`)
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("missing session folder exists after resume (status %d): %v", rec.Code, err)
		}
		detail := problemDetail(t, rec)
		if rec.Code != http.StatusConflict || detail != want {
			t.Fatalf("status = %d detail = %q, want 409 %q", rec.Code, detail, want)
		}
		if n := len(provider.startCalls()) + len(provider.resumeCalls()); n != 0 {
			t.Fatalf("provider calls = %d, want 0 when the folder is missing", n)
		}
	})

	t.Run("worktree outside the project", func(t *testing.T) {
		provider := newResumeHTTPProvider(nil)
		h := newStoredResumeHTTP(t, provider)
		outside := filepath.Join(t.TempDir(), "outside")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatalf("mkdir outside: %v", err)
		}
		const sessionID = "sess-http-outside"
		h.insertSession(t, store.Session{
			ID:              sessionID,
			ProjectID:       "proj-http",
			AgentID:         "agy",
			ModelID:         "m1",
			WorktreePath:    outside,
			Status:          string(agent.StateCompleted),
			NativeSessionID: "native-outside",
		})
		rec := h.postResume("/api/v1/sessions/"+sessionID+"/resume", `{}`)
		detail := problemDetail(t, rec)
		if rec.Code != http.StatusConflict || detail != want {
			t.Fatalf("status = %d detail = %q, want 409 %q", rec.Code, detail, want)
		}
		if n := len(provider.startCalls()) + len(provider.resumeCalls()); n != 0 {
			t.Fatalf("provider calls = %d, want 0 when the folder is outside the project", n)
		}
	})
}

func TestStoredResumeHTTPSpawnFailureNamesTheProviderAndInstallHint(t *testing.T) {
	spawnErr := &agent.AgentError{
		Kind:    agent.ErrorProcessCrash,
		Message: "failed to start ACP subprocess",
	}
	provider := newResumeHTTPProvider(spawnErr)
	h := newStoredResumeHTTP(t, provider)
	worktree := filepath.Join(h.project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	const sessionID = "sess-http-spawn"
	h.insertSession(t, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         "agy",
		ModelID:         "m1",
		WorktreePath:    worktree,
		Status:          string(agent.StateRunning),
		NativeSessionID: "native-spawn",
	})
	rec := h.postResume("/api/v1/sessions/"+sessionID+"/resume", `{}`)
	detail := problemDetail(t, rec)
	want := spawnErr.Error() + " Check that the agent is installed."
	if rec.Code != http.StatusInternalServerError || detail != want {
		t.Fatalf("status = %d detail = %q, want 500 %q", rec.Code, detail, want)
	}
	if starts := provider.startCalls(); len(starts) != 0 {
		t.Fatalf("StartSession calls = %d, want 0", len(starts))
	}
}

type storedResumeHTTP struct {
	router  http.Handler
	store   *store.SQLiteStore
	project string
	cookie  *http.Cookie
	idem    int
}

func newStoredResumeHTTP(t *testing.T, provider agent.AgentProvider) *storedResumeHTTP {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	st, err := store.Open(context.Background(), filepath.Join(root, "roam.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.CreateProject(context.Background(), store.Project{
		ID:   "proj-http",
		Name: "http",
		Path: project,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"agy": provider},
		FlushInterval: session.DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing: %v", err)
	}
	whois := &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: "alice@example.com"}}
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             whois,
		OwnerLogin:        "alice@example.com",
		Pairing:           pairing,
		AllowedOriginHost: "roam.tailnet.ts.net",
		MountAPI: func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          st,
				Engine:         eng,
				WorkspaceRoots: []string{root},
			})
		},
	})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	h := &storedResumeHTTP{router: router, store: st, project: project}
	h.pair(t, pairing)
	return h
}

func (h *storedResumeHTTP) pair(t *testing.T, pairing *auth.PairingService) {
	t.Helper()
	token, _, err := pairing.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	body := bytes.NewBufferString(`{"code":"` + token + `","device_name":"Test Phone"}`)
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/pair", body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pair status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == auth.DeviceCookieName {
			h.cookie = cookie
			return
		}
	}
	t.Fatal("pair response did not set a device cookie")
}

func (h *storedResumeHTTP) insertSession(t *testing.T, sess store.Session) {
	t.Helper()
	if err := h.store.CreateSession(context.Background(), sess); err != nil {
		t.Fatalf("create session %s: %v", sess.ID, err)
	}
}

func (h *storedResumeHTTP) postResume(path, body string) *httptest.ResponseRecorder {
	h.idem++
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net"+path, bytes.NewBufferString(body))
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	req.Header.Set(server.IdempotencyKeyHeader, "stored-resume-"+strconv.Itoa(h.idem))
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func problemDetail(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p server.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v; body %s", err, rec.Body.String())
	}
	return p.Detail
}

type resumeHTTPCall struct {
	op     string
	start  agent.StartRequest
	resume agent.ResumeRequest
}

type resumeHTTPProvider struct {
	mu        sync.Mutex
	calls     []resumeHTTPCall
	resumeErr error
	runs      map[string]chan agent.AgentEvent
}

func newResumeHTTPProvider(resumeErr error) *resumeHTTPProvider {
	return &resumeHTTPProvider{
		resumeErr: resumeErr,
		runs:      make(map[string]chan agent.AgentEvent),
	}
}

func (p *resumeHTTPProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, resumeHTTPCall{op: "start", start: req})
	events := make(chan agent.AgentEvent, 1)
	p.runs[req.SessionID] = events
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-fresh-" + req.SessionID,
		Events:          events,
	}, nil
}

func (p *resumeHTTPProvider) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *resumeHTTPProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, resumeHTTPCall{op: "resume", resume: req})
	if p.resumeErr != nil {
		return nil, p.resumeErr
	}
	events := make(chan agent.AgentEvent, 1)
	p.runs[req.SessionID] = events
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          events,
	}, nil
}

func (p *resumeHTTPProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *resumeHTTPProvider) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	events, ok := p.runs[sessionID]
	if !ok {
		return nil
	}
	delete(p.runs, sessionID)
	close(events)
	return nil
}

func (p *resumeHTTPProvider) startCalls() []agent.StartRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []agent.StartRequest
	for _, call := range p.calls {
		if call.op == "start" {
			out = append(out, call.start)
		}
	}
	return out
}

func (p *resumeHTTPProvider) resumeCalls() []agent.ResumeRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []agent.ResumeRequest
	for _, call := range p.calls {
		if call.op == "resume" {
			out = append(out, call.resume)
		}
	}
	return out
}
