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
	"strings"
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

const (
	storedHandoffPreviousAgent  = "agy"
	storedHandoffTargetAgent    = "codex"
	storedHandoffTargetModel    = "m-target"
	storedHandoffPreviousNative = "native-previous-stored"
	storedHandoffFreshNative    = "native-target-fresh"
	storedHandoffFailure        = "STORED_HANDOFF_FAILURE_REASON"
	storedHandoffSHA            = "storedsha00000000000000000000000000000000"
	storedHandoffFile           = "internal/stored_handoff.go"
	storedHandoffUntracked      = "notes/stored-handoff.txt"
	storedHandoffStep           = "completed-step: stored the checkpoint"
	storedHandoffNote           = "switch the stored model"
	storedHandoffListNewer      = "sess-list-newer"
	storedHandoffListOlder      = "sess-list-older"
)

func TestPostStoredPausedHandoffOnFreshEngineReturnsAcceptedAndTargetProviderDoubleStartsNewWithoutPreviousNativeID(t *testing.T) {
	assertPostStoredHandoffAccepted(t, agent.StatePausedResumable, "sess-http-paused", true)
}

func TestPostStoredCompletedHandoffOnFreshEngineReturnsAcceptedAndTargetProviderDoubleStartsNewWithoutPreviousNativeID(t *testing.T) {
	assertPostStoredHandoffAccepted(t, agent.StateCompleted, "sess-http-completed", false)
}

func TestPostLiveRunningHandoffStaysInvalidStateTransition(t *testing.T) {
	previous := newStoredHandoffDouble(storedHandoffFreshNative)
	target := newStoredHandoffDouble(storedHandoffFreshNative)
	h := newStoredHandoffHTTP(t, previous, target)
	useWorktree := false
	sess, err := h.eng.Create(context.Background(), session.CreateRequest{
		SessionID:   "sess-http-running",
		ProjectID:   "proj-http",
		AgentID:     storedHandoffPreviousAgent,
		ModelID:     "m-prev",
		UseWorktree: &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.Status != string(agent.StateRunning) {
		t.Fatalf("status after Create = %q, want %q", sess.Status, agent.StateRunning)
	}
	before := len(target.allCalls())
	rec := h.postHandoff(sess.ID, storedHandoffTargetAgent, storedHandoffTargetModel, storedHandoffNote)
	detail := problemDetail(t, rec)
	const want = "session: invalid state transition"
	if rec.Code != http.StatusConflict || detail != want {
		t.Fatalf("status = %d detail = %q, want 409 %q", rec.Code, detail, want)
	}
	if got := target.allCalls(); len(got) != before {
		t.Fatalf("target provider calls while running = %+v, want none", got[before:])
	}
}

func TestPostHandoffUnknownSessionStaysNotFound(t *testing.T) {
	previous := newStoredHandoffDouble(storedHandoffFreshNative)
	target := newStoredHandoffDouble(storedHandoffFreshNative)
	h := newStoredHandoffHTTP(t, previous, target)
	rec := h.postHandoff("missing-session", storedHandoffTargetAgent, storedHandoffTargetModel, storedHandoffNote)
	detail := problemDetail(t, rec)
	const want = "session: not found"
	if rec.Code != http.StatusNotFound || detail != want {
		t.Fatalf("status = %d detail = %q, want 404 %q", rec.Code, detail, want)
	}
	if n := len(target.startCalls()) + len(target.resumeCalls()); n != 0 {
		t.Fatalf("target provider calls = %d, want 0 for an unknown session", n)
	}
}

func TestPostHandoffUnknownTargetAgentSaysConnectOrSwitch(t *testing.T) {
	const targetID = "ghost"
	previous := newStoredHandoffDouble(storedHandoffFreshNative)
	target := newStoredHandoffDouble(storedHandoffFreshNative)
	h := newStoredHandoffHTTP(t, previous, target)
	worktree := filepath.Join(h.project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	const sessionID = "sess-http-ghost"
	h.insertStoredHandoff(t, sessionID, agent.StatePausedResumable, worktree, 0)
	rec := h.postHandoff(sessionID, targetID, storedHandoffTargetModel, storedHandoffNote)
	detail := problemDetail(t, rec)
	const want = `The agent "ghost" is not connected. Connect it, or switch model.`
	if rec.Code != http.StatusBadRequest || detail != want {
		t.Fatalf("status = %d detail = %q, want 400 %q", rec.Code, detail, want)
	}
	if n := len(previous.startCalls()) + len(previous.resumeCalls()) + len(target.startCalls()) + len(target.resumeCalls()); n != 0 {
		t.Fatalf("provider calls = %d, want 0 when the target agent is not connected", n)
	}
}

func assertPostStoredHandoffAccepted(t *testing.T, status agent.SessionState, sessionID string, checkListOrder bool) {
	t.Helper()
	// previous and target are provider doubles. The target must start new in the
	// stored work directory and must not receive the previous native id.
	previous := newStoredHandoffDouble(storedHandoffFreshNative)
	target := newStoredHandoffDouble(storedHandoffFreshNative)
	h := newStoredHandoffHTTP(t, previous, target)
	worktree := filepath.Join(h.project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	h.insertStoredHandoff(t, sessionID, status, worktree, 200)
	if checkListOrder {
		h.insertSpectator(t, storedHandoffListNewer, 300)
		h.insertSpectator(t, storedHandoffListOlder, 100)
	}
	if _, _, err := h.eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe before handoff = %v, want no map entry on the fresh engine", err)
	}
	var beforeList []string
	if checkListOrder {
		beforeList = spectatorOrder(h.sessionIDs(t), storedHandoffListNewer, storedHandoffListOlder)
	}

	rec := h.postHandoff(sessionID, storedHandoffTargetAgent, storedHandoffTargetModel, storedHandoffNote)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d detail = %q, want 202 for stored %s", rec.Code, problemDetail(t, rec), status)
	}
	var body struct {
		Session struct {
			ID              string `json:"id"`
			AgentID         string `json:"agent_id"`
			ModelID         string `json:"model_id"`
			WorktreePath    string `json:"worktree_path"`
			Status          string `json:"status"`
			NativeSessionID string `json:"native_session_id"`
		} `json:"session"`
		HandoffCheckpointID string `json:"handoff_checkpoint_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode handoff body: %v; body %s", err, rec.Body.String())
	}
	if body.Session.ID != sessionID || body.Session.Status != string(agent.StateRunning) {
		t.Fatalf("session = id %q status %q, want %s running", body.Session.ID, body.Session.Status, sessionID)
	}
	if body.Session.AgentID != storedHandoffTargetAgent || body.Session.ModelID != storedHandoffTargetModel {
		t.Fatalf("agent/model = %s/%s, want %s/%s", body.Session.AgentID, body.Session.ModelID, storedHandoffTargetAgent, storedHandoffTargetModel)
	}
	if body.Session.WorktreePath != worktree {
		t.Fatalf("worktree = %q, want %q", body.Session.WorktreePath, worktree)
	}
	if body.Session.NativeSessionID != storedHandoffFreshNative {
		t.Fatalf("native id = %q, want the new id %q from the target start, not %q", body.Session.NativeSessionID, storedHandoffFreshNative, storedHandoffPreviousNative)
	}
	if body.HandoffCheckpointID != "cp-"+sessionID {
		t.Fatalf("handoff_checkpoint_id = %q, want %q", body.HandoffCheckpointID, "cp-"+sessionID)
	}
	assertHTTPTargetStartedNew(t, previous, target, sessionID, worktree)
	if checkListOrder {
		afterList := spectatorOrder(h.sessionIDs(t), storedHandoffListNewer, storedHandoffListOlder)
		if strings.Join(afterList, ",") != strings.Join(beforeList, ",") {
			t.Fatalf("list order of sessions that were not switched = %v, want %v unchanged", afterList, beforeList)
		}
	}
}

func assertHTTPTargetStartedNew(t *testing.T, previous, target *storedHandoffDouble, sessionID, worktree string) {
	t.Helper()
	for _, call := range previous.resumeCalls() {
		if call.NativeSessionID == storedHandoffPreviousNative {
			t.Errorf("previous provider Resume received the previous native id %s", storedHandoffPreviousNative)
		}
	}
	if starts := previous.startCalls(); len(starts) != 0 {
		t.Errorf("previous provider StartSession calls = %d, want 0", len(starts))
	}
	for _, call := range target.resumeCalls() {
		if call.NativeSessionID == storedHandoffPreviousNative {
			t.Errorf("target Resume was called with the previous native id %s; StartSession is the call", storedHandoffPreviousNative)
		}
	}
	starts := target.startCalls()
	if len(starts) != 1 {
		t.Fatalf("target StartSession calls = %d, want 1", len(starts))
	}
	start := starts[0]
	if start.SessionID != sessionID || start.WorkDir != worktree || start.ModelID != storedHandoffTargetModel {
		t.Fatalf("target start = session %q workdir %q model %q, want %s %s %s", start.SessionID, start.WorkDir, start.ModelID, sessionID, worktree, storedHandoffTargetModel)
	}
	for _, want := range []string{
		storedHandoffFailure,
		storedHandoffSHA,
		storedHandoffFile,
		storedHandoffUntracked,
		storedHandoffStep,
		storedHandoffNote,
	} {
		if !strings.Contains(start.InitialPrompt, want) {
			t.Errorf("target StartSession prompt missing %q\nprompt:\n%s", want, start.InitialPrompt)
		}
	}
}

func spectatorOrder(ids []string, want ...string) []string {
	var got []string
	for _, id := range ids {
		for _, w := range want {
			if id == w {
				got = append(got, id)
			}
		}
	}
	return got
}

type storedHandoffHTTP struct {
	router  http.Handler
	store   *store.SQLiteStore
	eng     *session.SessionEngine
	project string
	cookie  *http.Cookie
	idem    int
}

func newStoredHandoffHTTP(t *testing.T, previous, target agent.AgentProvider) *storedHandoffHTTP {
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
		Store:     st,
		Worktrees: vcs.NewWorktreeManager(t.TempDir()),
		Leases:    vcs.NewWriterLease(),
		Providers: map[string]agent.AgentProvider{
			storedHandoffPreviousAgent: previous,
			storedHandoffTargetAgent:   target,
		},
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
	h := &storedHandoffHTTP{router: router, store: st, eng: eng, project: project}
	h.pair(t, pairing)
	return h
}

func (h *storedHandoffHTTP) pair(t *testing.T, pairing *auth.PairingService) {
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

func (h *storedHandoffHTTP) insertStoredHandoff(t *testing.T, sessionID string, status agent.SessionState, worktree string, updatedAt int64) {
	t.Helper()
	ctx := context.Background()
	if err := h.store.CreateSession(ctx, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         storedHandoffPreviousAgent,
		ModelID:         "m-prev",
		WorktreePath:    worktree,
		Status:          string(status),
		NativeSessionID: storedHandoffPreviousNative,
		UpdatedAt:       updatedAt,
	}); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
	payload, err := json.Marshal(agent.Block{Kind: "markdown", Content: storedHandoffStep})
	if err != nil {
		t.Fatalf("encode completed step: %v", err)
	}
	if _, err := h.store.AppendEvents(ctx, []store.Event{{
		SessionID:   sessionID,
		Seq:         1,
		Kind:        string(agent.EventBlock),
		PayloadJSON: string(payload),
	}}); err != nil {
		t.Fatalf("append completed step: %v", err)
	}
	diff := "diff --git a/" + storedHandoffFile + " b/" + storedHandoffFile + "\n+kept\n"
	if err := h.store.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-" + sessionID,
		SessionID:             sessionID,
		StepIndex:             1,
		NativeSessionID:       storedHandoffPreviousNative,
		SummaryBrief:          storedHandoffFailure,
		GitHeadSHA:            storedHandoffSHA,
		DiffPatch:             diff,
		UntrackedManifestJSON: `[{"path":"` + storedHandoffUntracked + `"}]`,
		FailureReason:         storedHandoffFailure,
	}); err != nil {
		t.Fatalf("save checkpoint %s: %v", sessionID, err)
	}
}

func (h *storedHandoffHTTP) insertSpectator(t *testing.T, sessionID string, updatedAt int64) {
	t.Helper()
	if err := h.store.CreateSession(context.Background(), store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         storedHandoffPreviousAgent,
		ModelID:         "m-prev",
		WorktreePath:    h.project,
		Status:          string(agent.StatePausedResumable),
		NativeSessionID: "native-" + sessionID,
		UpdatedAt:       updatedAt,
	}); err != nil {
		t.Fatalf("create spectator %s: %v", sessionID, err)
	}
}

func (h *storedHandoffHTTP) postHandoff(sessionID, agentID, modelID, note string) *httptest.ResponseRecorder {
	body, err := json.Marshal(map[string]string{
		"target_agent_id": agentID,
		"target_model_id": modelID,
		"note":            note,
	})
	if err != nil {
		return httptest.NewRecorder()
	}
	h.idem++
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/sessions/"+sessionID+"/handoff", bytes.NewReader(body))
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	req.Header.Set(server.IdempotencyKeyHeader, "stored-handoff-"+strconv.Itoa(h.idem))
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func (h *storedHandoffHTTP) sessionIDs(t *testing.T) []string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/sessions", nil)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Items []struct {
			ID        string `json:"id"`
			UpdatedAt int64  `json:"updated_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode session list: %v; body %s", err, rec.Body.String())
	}
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
		if i == 0 {
			continue
		}
		prev := page.Items[i-1]
		if prev.UpdatedAt < item.UpdatedAt || (prev.UpdatedAt == item.UpdatedAt && prev.ID < item.ID) {
			t.Fatalf("session list order = %v, want updated_at DESC, id DESC", ids)
		}
	}
	return ids
}

type storedHandoffCall struct {
	op     string
	start  agent.StartRequest
	resume agent.ResumeRequest
}

type storedHandoffRun struct {
	events chan agent.AgentEvent
	closed bool
}

type storedHandoffDouble struct {
	mu          sync.Mutex
	calls       []storedHandoffCall
	runs        map[string]*storedHandoffRun
	freshNative string
}

func newStoredHandoffDouble(freshNative string) *storedHandoffDouble {
	return &storedHandoffDouble{
		runs:        make(map[string]*storedHandoffRun),
		freshNative: freshNative,
	}
}

func (p *storedHandoffDouble) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedHandoffCall{op: "start", start: req})
	run := &storedHandoffRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	native := p.freshNative
	if native == "" {
		native = "native-" + req.SessionID
	}
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: native,
		Events:          run.events,
	}, nil
}

func (p *storedHandoffDouble) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *storedHandoffDouble) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedHandoffCall{op: "resume", resume: req})
	run := &storedHandoffRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *storedHandoffDouble) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *storedHandoffDouble) Stop(_ context.Context, sessionID string) error {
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

func (p *storedHandoffDouble) allCalls() []storedHandoffCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]storedHandoffCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *storedHandoffDouble) startCalls() []agent.StartRequest {
	var out []agent.StartRequest
	for _, call := range p.allCalls() {
		if call.op == "start" {
			out = append(out, call.start)
		}
	}
	return out
}

func (p *storedHandoffDouble) resumeCalls() []agent.ResumeRequest {
	var out []agent.ResumeRequest
	for _, call := range p.allCalls() {
		if call.op == "resume" {
			out = append(out, call.resume)
		}
	}
	return out
}
