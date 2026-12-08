package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
)

const (
	storedInputBrief = "STORED_INPUT_CHECKPOINT_BRIEF"
	storedInputText  = "deliver this stored text once"
)

func TestPostStoredACPInputOnFreshEngineWhenProviderDoubleResumes(t *testing.T) {
	const sessionID = "sess-http-acp"
	const nativeID = "native-http-acp"
	provider := newStoredInputHTTPProvider(nil)
	h := newStoredInputHTTP(t, provider)
	h.insertPaused(t, sessionID, nativeID, storedInputBrief)
	if _, _, err := h.eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe before input = %v, want no map entry on the fresh engine", err)
	}

	rec := h.postJSON("/api/v1/sessions/"+sessionID+"/input", `{"text":`+strconv.Quote(storedInputText)+`}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d detail = %q, want 202", rec.Code, problemDetail(t, rec))
	}
	assertOneAcceptedText(t, h.store, sessionID, storedInputText, rec.Body.Bytes())
	resumes := provider.resumeCalls()
	if len(resumes) != 1 || resumes[0].SessionID != sessionID || resumes[0].NativeSessionID != nativeID {
		t.Fatalf("provider Resume calls = %+v, want one reopen of %s", resumes, nativeID)
	}
	if starts := provider.startCalls(); len(starts) != 0 {
		t.Fatalf("StartSession calls = %+v, want 0 when the provider double reopens the native session", starts)
	}
	if got := httpACPTextDeliveries(provider, storedInputText); got != 1 {
		t.Fatalf("provider saw %q %d times, want 1", storedInputText, got)
	}
	if prompt := provider.promptText(); strings.Contains(prompt, storedInputBrief) {
		t.Fatalf("checkpoint brief was pasted into the reopen: %q", prompt)
	}
	assertSessionRunning(t, h.store, sessionID, nativeID)
}

func TestPostStoredInputStartsOnceWhenProviderDoubleReturnsCapabilityUnsupportedBecauseRealPTYCannotResume(t *testing.T) {
	const sessionID = "sess-http-pty"
	const nativeID = "native-http-pty"
	provider := newStoredInputHTTPProvider(&agent.AgentError{
		Kind:    agent.ErrorKind("CAPABILITY_UNSUPPORTED"),
		Message: "session resume is not supported",
	})
	h := newStoredInputHTTP(t, provider)
	h.insertPaused(t, sessionID, nativeID, storedInputBrief)
	if _, _, err := h.eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe before input = %v, want no map entry on the fresh engine", err)
	}

	rec := h.postJSON("/api/v1/sessions/"+sessionID+"/input", `{"text":`+strconv.Quote(storedInputText)+`}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d detail = %q, want 202", rec.Code, problemDetail(t, rec))
	}
	assertOneAcceptedText(t, h.store, sessionID, storedInputText, rec.Body.Bytes())
	resumes := provider.resumeCalls()
	if len(resumes) != 1 || resumes[0].NativeSessionID != nativeID {
		t.Fatalf("provider Resume calls = %+v, want one call with %s before the fresh start", resumes, nativeID)
	}
	starts := provider.startCalls()
	if len(starts) != 1 {
		t.Fatalf("StartSession calls = %d, want 1", len(starts))
	}
	prompt := starts[0].InitialPrompt
	if !strings.Contains(prompt, storedInputBrief) || !strings.Contains(prompt, storedInputText) {
		t.Fatalf("StartSession prompt = %q, want the checkpoint brief and the text", prompt)
	}
	for _, in := range provider.inputCalls() {
		if strings.Contains(in.Text, storedInputText) {
			t.Fatalf("SendInput was called with the same text: text=%q", in.Text)
		}
	}
	assertSessionRunning(t, h.store, sessionID, "")
}

func TestPostPausedStoredAudioWhenProviderDoubleResumes(t *testing.T) {
	const sessionID = "sess-http-audio"
	const nativeID = "native-http-audio"
	clip := wavClip(t)
	provider := newStoredInputHTTPProvider(nil)
	h := newStoredInputHTTP(t, provider)
	h.insertPaused(t, sessionID, nativeID, storedInputBrief)
	if _, _, err := h.eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe before audio = %v, want no map entry on the fresh engine", err)
	}

	body, contentType := multipartAudio(t, clip)
	rec := h.postBody("/api/v1/sessions/"+sessionID+"/input", contentType, body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d detail = %q, want 202", rec.Code, problemDetail(t, rec))
	}
	assertOneAcceptedAudio(t, h.store, sessionID, len(clip), rec.Body.Bytes())
	inputs := provider.inputCalls()
	if len(inputs) != 1 || inputs[0].Text != "" || inputs[0].Audio == nil ||
		inputs[0].Audio.Format != audioMIMEType || !bytes.Equal(inputs[0].Audio.Data, clip) {
		t.Fatalf("provider SendInput = %s, want one audio clip and no text prompt", describeHTTPInputs(inputs))
	}
	for _, start := range provider.startCalls() {
		if strings.TrimSpace(start.InitialPrompt) == "" {
			t.Fatalf("StartSession used an empty text prompt")
		}
	}
	assertSessionRunning(t, h.store, sessionID, nativeID)
}

func TestPostPausedStoredAudioEmptyFileStaysBadRequest(t *testing.T) {
	const sessionID = "sess-http-empty-audio"
	provider := newStoredInputHTTPProvider(nil)
	h := newStoredInputHTTP(t, provider)
	h.insertPaused(t, sessionID, "native-http-empty", storedInputBrief)

	body, contentType := multipartAudio(t, nil)
	rec := h.postBody("/api/v1/sessions/"+sessionID+"/input", contentType, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d detail = %q, want 400 %q", rec.Code, problemDetail(t, rec), "audio file is empty")
	}
	if detail := problemDetail(t, rec); detail != "audio file is empty" {
		t.Fatalf("detail = %q, want %q", detail, "audio file is empty")
	}
	if calls := provider.allCalls(); len(calls) != 0 {
		t.Fatalf("provider calls = %+v, want 0 for an empty audio file", calls)
	}
	got, err := h.store.GetSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Status != string(agent.StatePausedResumable) {
		t.Fatalf("status = %q, want %q", got.Status, agent.StatePausedResumable)
	}
}

func TestPostInputUnknownSessionIsNotFound(t *testing.T) {
	provider := newStoredInputHTTPProvider(nil)
	h := newStoredInputHTTP(t, provider)
	rec := h.postJSON("/api/v1/sessions/missing-session/input", `{"text":"hello"}`)
	detail := problemDetail(t, rec)
	if rec.Code != http.StatusNotFound || detail != "session: not found" {
		t.Fatalf("status = %d detail = %q, want 404 %q", rec.Code, detail, "session: not found")
	}
	if calls := provider.allCalls(); len(calls) != 0 {
		t.Fatalf("provider calls = %+v, want 0 for an unknown id", calls)
	}
}

func TestWebsocketReplayReturnsStoredEventsWhenSessionIsNotInTheEngineMap(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	st, err := store.Open(ctx, filepath.Join(root, "roam.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.CreateProject(ctx, store.Project{
		ID:   "proj-ws-stored",
		Name: "ws",
		Path: project,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		FlushInterval: session.DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	const sessionID = "sess-ws-stored"
	if err := st.CreateSession(ctx, store.Session{
		ID:        sessionID,
		ProjectID: "proj-ws-stored",
		AgentID:   "agy",
		ModelID:   "m1",
		Status:    string(agent.StatePausedResumable),
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe before replay = %v, want no map entry", err)
	}
	kept, err := st.AppendEvents(ctx, []store.Event{
		chunkEvent(sessionID, 0, 1, "stored-one"),
		chunkEvent(sessionID, 0, 2, "stored-two"),
	})
	if err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}
	if len(kept) != 2 || kept[0].ID == 0 || kept[1].ID <= kept[0].ID {
		t.Fatalf("AppendEvents returned %+v, want two stored events", kept)
	}

	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing: %v", err)
	}
	hub := server.NewWSHub(server.WSHubConfig{
		Store:             st,
		Engine:            eng,
		WhoIs:             &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: wsOwner}},
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
	})
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	cookie := pairTestDevice(t, pairing)
	conn, resp, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?session_id="+sessionID+"&after=0", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Origin": {wsOrigin},
			"Cookie": {cookie.Name + "=" + cookie.Value},
		},
	})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial stored session: status %d: %v", status, err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	got := readReplay(t, conn, 2)
	assertChunk(t, got[0], sessionID, kept[0].ID, "stored-one")
	assertChunk(t, got[1], sessionID, kept[1].ID, "stored-two")
	assertNoExtraFrame(t, conn)
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Subscribe after replay = %v, want the engine map to stay empty", err)
	}
}

func assertOneAcceptedText(t *testing.T, st *store.SQLiteStore, sessionID, text string, body []byte) {
	t.Helper()
	ev := oneAcceptedInput(t, st, sessionID, body)
	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(ev.PayloadJSON), &payload); err != nil {
		t.Fatalf("decode event.input: %v (%s)", err, ev.PayloadJSON)
	}
	if payload.Text != text || strings.Contains(ev.PayloadJSON, storedInputBrief) {
		t.Fatalf("stored user event = %s, want text %q and not the checkpoint brief", ev.PayloadJSON, text)
	}
}

func assertOneAcceptedAudio(t *testing.T, st *store.SQLiteStore, sessionID string, size int, body []byte) {
	t.Helper()
	ev := oneAcceptedInput(t, st, sessionID, body)
	var payload struct {
		Text     string `json:"text"`
		Filename string `json:"filename"`
		MIME     string `json:"mime"`
		Size     int    `json:"size"`
	}
	if err := json.Unmarshal([]byte(ev.PayloadJSON), &payload); err != nil {
		t.Fatalf("decode event.input: %v (%s)", err, ev.PayloadJSON)
	}
	if payload.Text != "" || payload.Filename != audioFileName || payload.MIME != audioMIMEType || payload.Size != size {
		t.Fatalf("stored user event = %+v, want filename=%s mime=%s size=%d and no text prompt", payload, audioFileName, audioMIMEType, size)
	}
}

func oneAcceptedInput(t *testing.T, st *store.SQLiteStore, sessionID string, body []byte) store.Event {
	t.Helper()
	var accepted struct {
		AcceptedEventID int64 `json:"accepted_event_id"`
	}
	if err := json.Unmarshal(body, &accepted); err != nil || accepted.AcceptedEventID <= 0 {
		t.Fatalf("accepted_event_id missing in %s", body)
	}
	events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 100)
	if err != nil {
		t.Fatalf("ListEventsAfter: %v", err)
	}
	var inputs []store.Event
	for _, ev := range events {
		if ev.Kind == "event.input" {
			inputs = append(inputs, ev)
		}
	}
	if len(inputs) != 1 || inputs[0].ID != accepted.AcceptedEventID || inputs[0].SessionID != sessionID {
		t.Fatalf("event.input rows = %+v, want one accepted user event id %d", inputs, accepted.AcceptedEventID)
	}
	return inputs[0]
}

func assertSessionRunning(t *testing.T, st *store.SQLiteStore, sessionID, nativeID string) {
	t.Helper()
	got, err := st.GetSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Status != string(agent.StateRunning) {
		t.Fatalf("stored session status = %q, want %q", got.Status, agent.StateRunning)
	}
	if nativeID != "" && got.NativeSessionID != nativeID {
		t.Fatalf("stored native id = %q, want %q", got.NativeSessionID, nativeID)
	}
}

func httpACPTextDeliveries(p *storedInputHTTPProvider, text string) int {
	n := 0
	for _, call := range p.resumeCalls() {
		if strings.Contains(call.OverridePrompt, text) {
			n++
		}
	}
	for _, in := range p.inputCalls() {
		if strings.Contains(in.Text, text) {
			n++
		}
	}
	return n
}

type storedInputHTTP struct {
	router  http.Handler
	store   *store.SQLiteStore
	eng     *session.SessionEngine
	project string
	cookie  *http.Cookie
	idem    int
}

func newStoredInputHTTP(t *testing.T, provider agent.AgentProvider) *storedInputHTTP {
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
	h := &storedInputHTTP{router: router, store: st, eng: eng}
	h.pair(t, pairing)
	h.project = project
	return h
}

func (h *storedInputHTTP) pair(t *testing.T, pairing *auth.PairingService) {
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

func (h *storedInputHTTP) insertPaused(t *testing.T, sessionID, nativeID, brief string) {
	t.Helper()
	ctx := context.Background()
	if err := h.store.CreateSession(ctx, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-http",
		AgentID:         "agy",
		ModelID:         "m1",
		WorktreePath:    h.project,
		Status:          string(agent.StatePausedResumable),
		NativeSessionID: nativeID,
	}); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
	if brief == "" {
		return
	}
	if err := h.store.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-" + sessionID,
		SessionID:             sessionID,
		StepIndex:             1,
		NativeSessionID:       nativeID,
		SummaryBrief:          brief,
		UntrackedManifestJSON: "[]",
	}); err != nil {
		t.Fatalf("save checkpoint %s: %v", sessionID, err)
	}
}

func (h *storedInputHTTP) postJSON(path, body string) *httptest.ResponseRecorder {
	return h.postBody(path, "application/json", strings.NewReader(body))
}

func (h *storedInputHTTP) postBody(path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	h.idem++
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net"+path, body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")
	req.Header.Set(server.IdempotencyKeyHeader, "stored-input-"+strconv.Itoa(h.idem))
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

type storedInputHTTPCall struct {
	op     string
	start  agent.StartRequest
	resume agent.ResumeRequest
	input  agent.Input
}

type storedInputHTTPRun struct {
	events chan agent.AgentEvent
	closed bool
}

type storedInputHTTPProvider struct {
	mu        sync.Mutex
	calls     []storedInputHTTPCall
	runs      map[string]*storedInputHTTPRun
	resumeErr error
}

func newStoredInputHTTPProvider(resumeErr error) *storedInputHTTPProvider {
	return &storedInputHTTPProvider{
		runs:      make(map[string]*storedInputHTTPRun),
		resumeErr: resumeErr,
	}
}

func (p *storedInputHTTPProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputHTTPCall{op: "start", start: req})
	run := &storedInputHTTPRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-fresh-" + req.SessionID,
		Events:          run.events,
	}, nil
}

func (p *storedInputHTTPProvider) SendInput(_ context.Context, _ string, input agent.Input) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputHTTPCall{op: "input", input: copyHTTPInput(input)})
	return nil
}

func (p *storedInputHTTPProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputHTTPCall{op: "resume", resume: req})
	if p.resumeErr != nil {
		return nil, p.resumeErr
	}
	run := &storedInputHTTPRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *storedInputHTTPProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *storedInputHTTPProvider) Stop(_ context.Context, sessionID string) error {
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

func (p *storedInputHTTPProvider) allCalls() []storedInputHTTPCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]storedInputHTTPCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *storedInputHTTPProvider) startCalls() []agent.StartRequest {
	var out []agent.StartRequest
	for _, call := range p.allCalls() {
		if call.op == "start" {
			out = append(out, call.start)
		}
	}
	return out
}

func (p *storedInputHTTPProvider) resumeCalls() []agent.ResumeRequest {
	var out []agent.ResumeRequest
	for _, call := range p.allCalls() {
		if call.op == "resume" {
			out = append(out, call.resume)
		}
	}
	return out
}

func (p *storedInputHTTPProvider) inputCalls() []agent.Input {
	var out []agent.Input
	for _, call := range p.allCalls() {
		if call.op == "input" {
			out = append(out, call.input)
		}
	}
	return out
}

func (p *storedInputHTTPProvider) promptText() string {
	var b strings.Builder
	for _, call := range p.allCalls() {
		b.WriteString(call.start.InitialPrompt)
		b.WriteString(call.resume.OverridePrompt)
		b.WriteString(call.input.Text)
	}
	return b.String()
}

func copyHTTPInput(input agent.Input) agent.Input {
	if input.Audio == nil {
		return input
	}
	cp := *input.Audio
	cp.Data = append([]byte(nil), input.Audio.Data...)
	input.Audio = &cp
	return input
}

func describeHTTPInputs(inputs []agent.Input) string {
	parts := make([]string, 0, len(inputs))
	for _, in := range inputs {
		n := 0
		format := ""
		if in.Audio != nil {
			n = len(in.Audio.Data)
			format = in.Audio.Format
		}
		parts = append(parts, "text="+strconv.Quote(in.Text)+" audio="+format+" bytes="+strconv.Itoa(n))
	}
	return strings.Join(parts, "; ")
}
