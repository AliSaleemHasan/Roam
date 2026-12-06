package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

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

// liveAgent is the external agent port. Real ACP and PTY adapters do not emit
// every persisted kind (block is not produced by either), so the engine is
// driven through AgentProvider while SQLite, SessionEngine, and WSHub stay real.
type liveAgent struct {
	mu       sync.Mutex
	sessions map[string]chan agent.AgentEvent
}

func newLiveAgent() *liveAgent {
	return &liveAgent{sessions: make(map[string]chan agent.AgentEvent)}
}

func (a *liveAgent) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	ch := make(chan agent.AgentEvent, 16)
	a.mu.Lock()
	a.sessions[req.SessionID] = ch
	a.mu.Unlock()
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          ch,
	}, nil
}

func (a *liveAgent) SendInput(context.Context, string, agent.Input) error { return nil }

func (a *liveAgent) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	return a.StartSession(context.Background(), agent.StartRequest{SessionID: req.SessionID})
}

func (a *liveAgent) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (a *liveAgent) Stop(_ context.Context, sessionID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	ch := a.sessions[sessionID]
	if ch == nil {
		return nil
	}
	delete(a.sessions, sessionID)
	close(ch)
	return nil
}

func (a *liveAgent) emit(t *testing.T, sessionID string, ev agent.AgentEvent) {
	t.Helper()
	a.mu.Lock()
	ch := a.sessions[sessionID]
	a.mu.Unlock()
	if ch == nil {
		t.Fatalf("agent session %s is not running", sessionID)
	}
	ev.SessionID = sessionID
	ch <- ev
}

type liveFrame struct {
	Type       string          `json:"type"`
	ID         int64           `json:"id"`
	SessionID  string          `json:"session_id"`
	Chunk      json.RawMessage `json:"chunk"`
	Block      json.RawMessage `json:"block"`
	Permission json.RawMessage `json:"permission"`
	Status     json.RawMessage `json:"status"`
	Error      json.RawMessage `json:"error"`
	Input      json.RawMessage `json:"input"`
}

func (fr liveFrame) payload() json.RawMessage {
	switch fr.Type {
	case "event.chunk":
		return fr.Chunk
	case "event.block":
		return fr.Block
	case "event.permission":
		return fr.Permission
	case "event.status":
		return fr.Status
	case "event.error":
		return fr.Error
	case "event.input":
		return fr.Input
	default:
		return nil
	}
}

type liveHarness struct {
	st     *store.SQLiteStore
	eng    *session.SessionEngine
	agent  *liveAgent
	srv    *httptest.Server
	cookie *http.Cookie
	client *http.Client
}

func newLiveHarness(t *testing.T) *liveHarness {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "roam.db")
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		_ = st.Close()
		t.Fatalf("NewPairingService: %v", err)
	}
	agentPort := newLiveAgent()
	project := t.TempDir()
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:     st,
		Worktrees: vcs.NewWorktreeManager(filepath.Join(t.TempDir(), "worktrees")),
		Providers: map[string]agent.AgentProvider{
			"agt": agentPort,
		},
		FlushInterval: session.DefaultFlushInterval,
	})
	if err := st.CreateProject(ctx, store.Project{
		ID:        "proj-live",
		Name:      "Live",
		Path:      project,
		UpdatedAt: time.Now().Unix(),
	}); err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("CreateProject: %v", err)
	}
	who := &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: wsOwner}}
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             who,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
		MountAPI: func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:  st,
				Engine: eng,
				Git:    vcs.NewGitDriver(),
			})
		},
	})
	if err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("NewRouter: %v", err)
	}
	hub := server.NewWSHub(server.WSHubConfig{
		Store:             st,
		Engine:            eng,
		WhoIs:             who,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			hub.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	}))
	h := &liveHarness{
		st:     st,
		eng:    eng,
		agent:  agentPort,
		srv:    srv,
		cookie: pairTestDevice(t, pairing),
		client: srv.Client(),
	}
	t.Cleanup(func() {
		srv.Close()
		_ = eng.Close(context.Background())
		_ = st.Close()
	})
	return h
}

func (h *liveHarness) postJSON(t *testing.T, path, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", wsOrigin)
	req.Header.Set("Cookie", h.cookie.Name+"="+h.cookie.Value)
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST %s: %v", path, err)
	}
	return resp.StatusCode, raw
}

func (h *liveHarness) startSession(t *testing.T) string {
	t.Helper()
	status, raw := h.postJSON(t, "/api/v1/sessions", `{"project_id":"proj-live","agent_id":"agt","model_id":"m1","use_worktree":false}`)
	if status != http.StatusCreated {
		t.Fatalf("POST /api/v1/sessions status = %d, want 201 (body: %s)", status, raw)
	}
	var out struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Session.ID == "" {
		t.Fatalf("decode create session %s: %v", raw, err)
	}
	return out.Session.ID
}

func (h *liveHarness) dial(t *testing.T, sessionID string, after int64) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/ws?session_id=" + sessionID + "&after=" + strconv.FormatInt(after, 10)
	conn, resp, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Origin": {wsOrigin},
			"Cookie": {h.cookie.Name + "=" + h.cookie.Value},
		},
	})
	if err != nil {
		status := 0
		body := ""
		if resp != nil {
			status = resp.StatusCode
			b, _ := io.ReadAll(resp.Body)
			body = string(b)
			resp.Body.Close()
		}
		t.Fatalf("dial %s: status %d: %v body %s", url, status, err, body)
	}
	conn.SetReadLimit(1 << 20)
	return conn
}

func (h *liveHarness) waitReady(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	payload, err := json.Marshal(map[string]string{"type": "ping"})
	if err != nil {
		t.Fatalf("marshal ping: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	fr, err := readLiveFrame(ctx, conn)
	if err != nil || fr.Type != "pong" {
		t.Fatalf("open /ws did not answer ping with pong: %v frame=%+v", err, fr)
	}
}

func (h *liveHarness) persisted(t *testing.T, sessionID string, n int) []store.Event {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var last []store.Event
	for time.Now().Before(deadline) {
		evs, err := h.st.ListEventsAfter(context.Background(), sessionID, 0, 100)
		if err != nil {
			t.Fatalf("ListEventsAfter: %v", err)
		}
		last = evs
		if len(evs) >= n {
			if len(evs) != n {
				t.Fatalf("persisted %s, want exactly %d events", summarizeEvents(evs), n)
			}
			return evs
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("persisted %s, want %d events", summarizeEvents(last), n)
	return nil
}

func readLiveFrame(ctx context.Context, conn *websocket.Conn) (liveFrame, error) {
	_, data, err := conn.Read(ctx)
	if err != nil {
		return liveFrame{}, err
	}
	var fr liveFrame
	if err := json.Unmarshal(data, &fr); err != nil {
		return liveFrame{}, fmt.Errorf("unmarshal %s: %w", data, err)
	}
	return fr, nil
}

func collectFrames(conn *websocket.Conn, n int, timeout time.Duration) ([]liveFrame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	got := make([]liveFrame, 0, n)
	for len(got) < n {
		fr, err := readLiveFrame(ctx, conn)
		if err != nil {
			return got, err
		}
		got = append(got, fr)
	}
	return got, nil
}

func assertNoLiveFrame(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	got, err := collectFrames(conn, 1, 300*time.Millisecond)
	if err == nil {
		t.Fatalf("websocket sent an extra frame type=%s id=%d", got[0].Type, got[0].ID)
	}
}

func assertLiveMatchesStore(t *testing.T, frames []liveFrame, rows []store.Event, markers []string) {
	t.Helper()
	if len(frames) != len(rows) {
		t.Fatalf("live frames %s, persisted %s", summarizeFrames(frames), summarizeEvents(rows))
	}
	for i := range rows {
		fr := frames[i]
		row := rows[i]
		if fr.Type != row.Kind || fr.ID != row.ID || fr.ID <= 0 || fr.SessionID != row.SessionID {
			t.Fatalf("frame[%d] type=%s id=%d session=%s, persisted kind=%s id=%d session=%s",
				i, fr.Type, fr.ID, fr.SessionID, row.Kind, row.ID, row.SessionID)
		}
		payload := fr.payload()
		if len(payload) == 0 || !jsonEqual(string(payload), row.PayloadJSON) {
			t.Fatalf("frame[%d] payload %s != persisted %s", i, payload, row.PayloadJSON)
		}
		if markers != nil && !strings.Contains(row.PayloadJSON, markers[i]) {
			t.Fatalf("persisted %s payload %s missing %q", row.Kind, row.PayloadJSON, markers[i])
		}
	}
}

func jsonEqual(a, b string) bool {
	var left, right any
	if json.Unmarshal([]byte(a), &left) != nil {
		return false
	}
	if json.Unmarshal([]byte(b), &right) != nil {
		return false
	}
	ab, errA := json.Marshal(left)
	bb, errB := json.Marshal(right)
	return errA == nil && errB == nil && string(ab) == string(bb)
}

func summarizeEvents(evs []store.Event) string {
	if len(evs) == 0 {
		return "(none)"
	}
	parts := make([]string, len(evs))
	for i, ev := range evs {
		parts[i] = fmt.Sprintf("%s#%d", ev.Kind, ev.ID)
	}
	return strings.Join(parts, ", ")
}

func summarizeFrames(frames []liveFrame) string {
	if len(frames) == 0 {
		return "(none)"
	}
	parts := make([]string, len(frames))
	for i, fr := range frames {
		parts[i] = fmt.Sprintf("%s#%d", fr.Type, fr.ID)
	}
	return strings.Join(parts, ", ")
}

func TestLiveSessionEventsReachOpenWebSocket(t *testing.T) {
	h := newLiveHarness(t)
	sessionID := h.startSession(t)
	conn := h.dial(t, sessionID, 0)
	defer conn.CloseNow()
	h.waitReady(t, conn)

	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:  agent.EventChunk,
		Chunk: &agent.Chunk{Stream: "assistant", Text: "hello-chunk"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:  agent.EventBlock,
		Block: &agent.Block{Kind: "markdown", Content: "hello-block"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StateRunning, Message: "live"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:       agent.EventPermission,
		Permission: &agent.PermissionRequest{ID: "perm-live", Title: "Run tests"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:  agent.EventError,
		Error: &agent.AgentError{Kind: agent.ErrorProtocol, Message: "boom"},
	})

	rows := h.persisted(t, sessionID, 5)
	frames, err := collectFrames(conn, len(rows), 3*time.Second)
	if err != nil {
		t.Fatalf("open /ws delivered %s; persisted %s were not published live with their sqlite ids: %v",
			summarizeFrames(frames), summarizeEvents(rows), err)
	}
	assertLiveMatchesStore(t, frames, rows, []string{
		"hello-chunk",
		"hello-block",
		"live",
		"perm-live",
		"boom",
	})
	assertNoLiveFrame(t, conn)
}

func TestSessionInputReachesOpenWebSocket(t *testing.T) {
	h := newLiveHarness(t)
	sessionID := h.startSession(t)
	conn := h.dial(t, sessionID, 0)
	defer conn.CloseNow()
	h.waitReady(t, conn)

	status, raw := h.postJSON(t, "/api/v1/sessions/"+sessionID+"/input", `{"text":"ship it"}`)
	if status != http.StatusAccepted {
		t.Fatalf("POST /input status = %d, want 202 (body: %s)", status, raw)
	}
	var accepted struct {
		AcceptedEventID int64 `json:"accepted_event_id"`
	}
	if err := json.Unmarshal(raw, &accepted); err != nil {
		t.Fatalf("decode input response %s: %v", raw, err)
	}
	rows := h.persisted(t, sessionID, 1)
	if len(rows) != 1 || rows[0].Kind != "event.input" || rows[0].ID != accepted.AcceptedEventID || accepted.AcceptedEventID <= 0 {
		t.Fatalf("accepted_event_id=%d persisted %s, want one event.input with that sqlite id", accepted.AcceptedEventID, summarizeEvents(rows))
	}
	frames, err := collectFrames(conn, 1, 3*time.Second)
	if err != nil {
		t.Fatalf("open /ws did not receive persisted event.input id=%d (%s): %v", accepted.AcceptedEventID, rows[0].PayloadJSON, err)
	}
	assertLiveMatchesStore(t, frames, rows, []string{"ship it"})
	if frames[0].ID != accepted.AcceptedEventID {
		t.Fatalf("live frame id=%d, want accepted_event_id=%d", frames[0].ID, accepted.AcceptedEventID)
	}
	assertNoLiveFrame(t, conn)
}

func TestWebSocketReconnectAfterSkipsSeenEvents(t *testing.T) {
	h := newLiveHarness(t)
	sessionID := h.startSession(t)
	conn := h.dial(t, sessionID, 0)
	h.waitReady(t, conn)

	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:  agent.EventChunk,
		Chunk: &agent.Chunk{Stream: "assistant", Text: "seen-live"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:  agent.EventBlock,
		Block: &agent.Block{Kind: "markdown", Content: "seen-block"},
	})
	seenRows := h.persisted(t, sessionID, 2)
	seenFrames, err := collectFrames(conn, len(seenRows), 3*time.Second)
	if err != nil {
		conn.CloseNow()
		t.Fatalf("open /ws delivered %s; persisted %s were not published live, so after= cannot mean already-seen ids: %v",
			summarizeFrames(seenFrames), summarizeEvents(seenRows), err)
	}
	assertLiveMatchesStore(t, seenFrames, seenRows, []string{"seen-live", "seen-block"})
	lastSeen := seenFrames[len(seenFrames)-1].ID
	conn.CloseNow()

	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:       agent.EventPermission,
		Permission: &agent.PermissionRequest{ID: "perm-missed", Title: "Missed prompt"},
	})
	h.agent.emit(t, sessionID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StateRunning, Message: "still-running"},
	})
	allRows := h.persisted(t, sessionID, 4)
	var missedRows []store.Event
	for _, row := range allRows {
		if row.ID > lastSeen {
			missedRows = append(missedRows, row)
		}
	}
	if len(missedRows) == 0 {
		t.Fatalf("no persisted events after id %d; all=%s", lastSeen, summarizeEvents(allRows))
	}

	replay := h.dial(t, sessionID, lastSeen)
	defer replay.CloseNow()
	got, err := collectFrames(replay, len(missedRows), 3*time.Second)
	if err != nil {
		t.Fatalf("reconnect after=%d delivered %s, want persisted missed %s: %v",
			lastSeen, summarizeFrames(got), summarizeEvents(missedRows), err)
	}
	assertLiveMatchesStore(t, got, missedRows, []string{"perm-missed", "still-running"})
	assertNoLiveFrame(t, replay)

	delivered := map[int64]string{}
	for _, fr := range append(append([]liveFrame{}, seenFrames...), got...) {
		if prev, ok := delivered[fr.ID]; ok {
			t.Fatalf("event id %d delivered twice (%s and %s)", fr.ID, prev, fr.Type)
		}
		delivered[fr.ID] = fr.Type
	}
	for _, row := range allRows {
		if delivered[row.ID] != row.Kind {
			t.Fatalf("sqlite %s#%d missing from live frames plus after=%d replay; got %s",
				row.Kind, row.ID, lastSeen, summarizeFrames(append(seenFrames, got...)))
		}
	}

	tail := h.dial(t, sessionID, got[len(got)-1].ID)
	defer tail.CloseNow()
	assertNoLiveFrame(t, tail)
}
