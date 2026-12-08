package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

const expiredPermissionDetail = "This permission expired. Send a message to continue."

func TestPostStoredPermissionOnFreshEngineReturnsExpiredConflict(t *testing.T) {
	h := newStoredPermissionHTTP(t)
	const sessionID = "sess-http-perm"
	const permID = "perm-http-stored"
	h.insertPendingPermission(t, sessionID, permID)
	ctx := context.Background()
	if _, err := h.eng.Get(ctx, sessionID); err != nil {
		t.Fatalf("Get(%s) = %v, want the stored row", sessionID, err)
	}
	if _, _, err := h.eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe = %v, want no map entry on the fresh engine", err)
	}
	before, err := h.store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt: %v", err)
	}
	if before.Status != "pending" || before.SessionID != sessionID {
		t.Fatalf("prompt before resolve = %+v, want pending for %s", before, sessionID)
	}

	rec := h.postPermission(sessionID, permID, "allow")
	detail := problemDetail(t, rec)
	if rec.Code != http.StatusConflict || detail != expiredPermissionDetail {
		t.Fatalf("status = %d detail = %q, want 409 %q", rec.Code, detail, expiredPermissionDetail)
	}
	got, err := h.store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after resolve: %v", err)
	}
	if got.Status != "expired" {
		t.Fatalf("prompt status = %q, want expired", got.Status)
	}
	if replies := h.provider.replies(); len(replies) != 0 || h.provider.opened() != 0 {
		t.Fatalf("provider calls after detached resolve = replies %d opened %d, want 0", len(replies), h.provider.opened())
	}

	h.postPermission(sessionID, permID, "deny")
	if replies := h.provider.replies(); len(replies) != 0 || h.provider.opened() != 0 {
		t.Fatalf("provider calls after a second resolve = replies %d opened %d, want 0", len(replies), h.provider.opened())
	}
	again, err := h.store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after second resolve: %v", err)
	}
	if again.Status != "expired" {
		t.Fatalf("prompt status after a second resolve = %q, want expired", again.Status)
	}
}

func TestPostLiveWaitingPermissionDeliversAllowOnce(t *testing.T) {
	h := newStoredPermissionHTTP(t)
	ctx := context.Background()
	useWorktree := false
	const sessionID = "sess-http-live-perm"
	const permID = "perm-http-live"
	sess, err := h.eng.Create(ctx, session.CreateRequest{
		SessionID:   sessionID,
		ProjectID:   "proj-http",
		AgentID:     "agy",
		ModelID:     "m1",
		UseWorktree: &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := h.eng.HandlePermissionRequest(ctx, sess.ID, agent.PermissionRequest{
		ID: permID, Title: "bash", Prompt: "Run the tests?",
	}); err != nil {
		t.Fatalf("HandlePermissionRequest: %v", err)
	}

	rec := h.postPermission(sess.ID, permID, "allow")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d detail = %q, want 200", rec.Code, problemDetail(t, rec))
	}
	var body struct {
		PermissionID string `json:"permission_id"`
		Status       string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode permission body: %v; body %s", err, rec.Body.String())
	}
	if body.PermissionID != permID || body.Status != string(agent.PermissionAllow) {
		t.Fatalf("permission = %+v, want %s allow", body, permID)
	}
	replies := h.provider.replies()
	if len(replies) != 1 || replies[0].SessionID != sess.ID || replies[0].Reply.PermissionID != permID || replies[0].Reply.Decision != agent.PermissionAllow {
		t.Fatalf("RespondPermission = %+v, want one allow for %s", replies, permID)
	}

	again := h.postPermission(sess.ID, permID, "deny")
	if again.Code != http.StatusOK {
		t.Fatalf("second status = %d detail = %q, want 200", again.Code, problemDetail(t, again))
	}
	if got := h.provider.replies(); len(got) != 1 || got[0].Reply.Decision != agent.PermissionAllow {
		t.Fatalf("RespondPermission after a second resolve = %+v, want one allow", got)
	}
}

func TestPostPermissionUnknownSessionWithNoPromptStaysNotFound(t *testing.T) {
	h := newStoredPermissionHTTP(t)
	rec := h.postPermission("missing-session", "perm-missing", "allow")
	detail := problemDetail(t, rec)
	if rec.Code != http.StatusNotFound || detail != "store: not found" {
		t.Fatalf("status = %d detail = %q, want 404 %q", rec.Code, detail, "store: not found")
	}
	if replies := h.provider.replies(); len(replies) != 0 || h.provider.opened() != 0 {
		t.Fatalf("provider calls = replies %d opened %d, want 0", len(replies), h.provider.opened())
	}
}

type storedPermissionHTTP struct {
	router   http.Handler
	store    *store.SQLiteStore
	eng      *session.SessionEngine
	provider *permissionHTTPDouble
	project  string
	cookie   *http.Cookie
	idem     int
}

func newStoredPermissionHTTP(t *testing.T) *storedPermissionHTTP {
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
	provider := newPermissionHTTPDouble()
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
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: "alice@example.com"}},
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
	h := &storedPermissionHTTP{
		router:   router,
		store:    st,
		eng:      eng,
		provider: provider,
		project:  project,
	}
	h.pair(t, pairing)
	return h
}

func (h *storedPermissionHTTP) pair(t *testing.T, pairing *auth.PairingService) {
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

func (h *storedPermissionHTTP) insertPendingPermission(t *testing.T, sessionID, permID string) {
	t.Helper()
	ctx := context.Background()
	if err := h.store.CreateSession(ctx, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         "agy",
		ModelID:         "m1",
		WorktreePath:    h.project,
		Status:          string(agent.StateWaitingPermission),
		NativeSessionID: "native-" + sessionID,
	}); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
	if err := h.store.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID:          permID,
		SessionID:   sessionID,
		ToolName:    "bash",
		PayloadJSON: `{"id":"` + permID + `","title":"bash","prompt":"Run the tests?"}`,
		Status:      "pending",
	}); err != nil {
		t.Fatalf("create permission %s: %v", permID, err)
	}
}

func (h *storedPermissionHTTP) postPermission(sessionID, permID, decision string) *httptest.ResponseRecorder {
	h.idem++
	body := `{"decision":"` + decision + `"}`
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/sessions/"+sessionID+"/permission/"+permID, bytes.NewBufferString(body))
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	req.Header.Set(server.IdempotencyKeyHeader, "stored-permission-"+strconv.Itoa(h.idem))
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

type recordedHTTPPermission struct {
	SessionID string
	Reply     agent.PermissionReply
}

type permissionHTTPRun struct {
	events chan agent.AgentEvent
	closed bool
}

type permissionHTTPDouble struct {
	mu          sync.Mutex
	repliesSeen []recordedHTTPPermission
	starts      int
	resumes     int
	runs        map[string]*permissionHTTPRun
}

func newPermissionHTTPDouble() *permissionHTTPDouble {
	return &permissionHTTPDouble{runs: make(map[string]*permissionHTTPRun)}
}

func (p *permissionHTTPDouble) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.starts++
	run := &permissionHTTPRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          run.events,
	}, nil
}

func (p *permissionHTTPDouble) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *permissionHTTPDouble) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resumes++
	run := &permissionHTTPRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *permissionHTTPDouble) RespondPermission(_ context.Context, sessionID string, reply agent.PermissionReply) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.repliesSeen = append(p.repliesSeen, recordedHTTPPermission{SessionID: sessionID, Reply: reply})
	return nil
}

func (p *permissionHTTPDouble) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	run, ok := p.runs[sessionID]
	if !ok || run.closed {
		return nil
	}
	run.closed = true
	close(run.events)
	return nil
}

func (p *permissionHTTPDouble) replies() []recordedHTTPPermission {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]recordedHTTPPermission, len(p.repliesSeen))
	copy(out, p.repliesSeen)
	return out
}

func (p *permissionHTTPDouble) opened() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.starts + p.resumes
}
