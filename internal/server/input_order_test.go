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

const (
	inputOrderProject  = "proj-order"
	inputOrderAgent    = "agt"
	inputOrderUserText = "user turn before the reply"
	inputOrderReply    = "agent reply during send"
)

// inputOrderProvider stands in for a live model, which is non-deterministic.
// SendInput emits one event.chunk and does not return until that row is stored,
// so the HTTP caller observes reply-versus-user ordering.
type inputOrderProvider struct {
	mu       sync.Mutex
	sessions map[string]chan agent.AgentEvent
	st       *store.SQLiteStore
	reply    string
}

func newInputOrderProvider(st *store.SQLiteStore) *inputOrderProvider {
	return &inputOrderProvider{
		sessions: make(map[string]chan agent.AgentEvent),
		st:       st,
		reply:    inputOrderReply,
	}
}

func (p *inputOrderProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	return p.open(req.SessionID), nil
}

func (p *inputOrderProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	return p.open(req.SessionID), nil
}

func (p *inputOrderProvider) open(sessionID string) *agent.SessionHandle {
	ch := make(chan agent.AgentEvent, 8)
	p.mu.Lock()
	if prev := p.sessions[sessionID]; prev != nil {
		close(prev)
	}
	p.sessions[sessionID] = ch
	p.mu.Unlock()
	return &agent.SessionHandle{
		SessionID:       sessionID,
		NativeSessionID: "native-" + sessionID,
		Events:          ch,
	}
}

func (p *inputOrderProvider) SendInput(ctx context.Context, sessionID string, _ agent.Input) error {
	p.mu.Lock()
	ch := p.sessions[sessionID]
	p.mu.Unlock()
	if ch == nil {
		return fmt.Errorf("input order provider: unknown session %s", sessionID)
	}
	ev := agent.AgentEvent{
		Type:      agent.EventChunk,
		SessionID: sessionID,
		Chunk:     &agent.Chunk{Stream: "assistant", Text: p.reply},
	}
	select {
	case ch <- ev:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
		return fmt.Errorf("input order provider: session %s did not accept event.chunk", sessionID)
	}

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		events, err := p.st.ListEventsAfter(context.Background(), sessionID, 0, 100)
		if err != nil {
			return err
		}
		for _, row := range events {
			if row.Kind == string(agent.EventChunk) && strings.Contains(row.PayloadJSON, p.reply) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return fmt.Errorf("input order provider: event.chunk %q was not stored before SendInput returned", p.reply)
		case <-ticker.C:
		}
	}
}

func (p *inputOrderProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *inputOrderProvider) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	ch := p.sessions[sessionID]
	if ch == nil {
		return nil
	}
	delete(p.sessions, sessionID)
	close(ch)
	return nil
}

type inputOrderHarness struct {
	st      *store.SQLiteStore
	eng     *session.SessionEngine
	srv     *httptest.Server
	cookie  *http.Cookie
	client  *http.Client
	project string
}

func newInputOrderHarness(t *testing.T) *inputOrderHarness {
	t.Helper()
	ctx := context.Background()
	project := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "roam.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	provider := newInputOrderProvider(st)
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:     st,
		Worktrees: vcs.NewWorktreeManager(filepath.Join(t.TempDir(), "worktrees")),
		Providers: map[string]agent.AgentProvider{
			inputOrderAgent: provider,
		},
		FlushInterval: session.DefaultFlushInterval,
	})
	if err := st.CreateProject(ctx, store.Project{
		ID:        inputOrderProject,
		Name:      "Order",
		Path:      project,
		UpdatedAt: time.Now().Unix(),
	}); err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("CreateProject: %v", err)
	}
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("NewPairingService: %v", err)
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
	client := srv.Client()
	client.Timeout = 8 * time.Second
	h := &inputOrderHarness{
		st:      st,
		eng:     eng,
		srv:     srv,
		cookie:  pairTestDevice(t, pairing),
		client:  client,
		project: project,
	}
	t.Cleanup(func() {
		srv.Close()
		_ = eng.Close(context.Background())
		_ = st.Close()
	})
	return h
}

func (h *inputOrderHarness) post(t *testing.T, path, contentType string, body io.Reader) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.srv.URL+path, body)
	if err != nil {
		t.Fatalf("new request %s: %v", path, err)
	}
	req.Header.Set("Content-Type", contentType)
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

func (h *inputOrderHarness) postJSON(t *testing.T, path, body string) (int, []byte) {
	t.Helper()
	return h.post(t, path, "application/json", strings.NewReader(body))
}

func (h *inputOrderHarness) postAudio(t *testing.T, sessionID string, clip []byte) (int, []byte) {
	t.Helper()
	body, contentType := multipartAudio(t, clip)
	return h.post(t, "/api/v1/sessions/"+sessionID+"/input", contentType, body)
}

func (h *inputOrderHarness) startSession(t *testing.T) string {
	t.Helper()
	status, raw := h.postJSON(t, "/api/v1/sessions", `{"project_id":"`+inputOrderProject+`","agent_id":"`+inputOrderAgent+`","model_id":"m1","use_worktree":false}`)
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

func (h *inputOrderHarness) insert(t *testing.T, sess store.Session) {
	t.Helper()
	if err := h.st.CreateSession(context.Background(), sess); err != nil {
		t.Fatalf("CreateSession %s: %v", sess.ID, err)
	}
}

func (h *inputOrderHarness) dial(t *testing.T, sessionID string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/ws?session_id=" + sessionID + "&after=0"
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

func (h *inputOrderHarness) waitReady(t *testing.T, conn *websocket.Conn) {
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

type inputOrderFrames struct {
	mu     sync.Mutex
	frames []liveFrame
}

func (h *inputOrderHarness) collect(t *testing.T, conn *websocket.Conn) *inputOrderFrames {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := &inputOrderFrames{}
	go func() {
		for {
			fr, err := readLiveFrame(ctx, conn)
			if err != nil {
				return
			}
			if fr.Type == "pong" {
				continue
			}
			log.mu.Lock()
			log.frames = append(log.frames, fr)
			log.mu.Unlock()
		}
	}()
	return log
}

func (log *inputOrderFrames) snapshot() []liveFrame {
	log.mu.Lock()
	defer log.mu.Unlock()
	out := make([]liveFrame, len(log.frames))
	copy(out, log.frames)
	return out
}

func TestInputOrder(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		h := newInputOrderHarness(t)
		sessionID := h.startSession(t)
		conn := h.dial(t, sessionID)
		defer conn.CloseNow()
		h.waitReady(t, conn)
		frames := h.collect(t, conn)

		status, raw := h.postJSON(t, "/api/v1/sessions/"+sessionID+"/input", `{"text":`+strconv.Quote(inputOrderUserText)+`}`)
		if status != http.StatusAccepted {
			t.Fatalf("POST text input status = %d, want 202 (body: %s)", status, raw)
		}
		inputID, chunkID := assertStoredInputBeforeChunk(t, h.st, sessionID, inputOrderUserText, inputOrderReply)
		assertAcceptedEventID(t, raw, inputID)
		assertSocketInputBeforeChunk(t, frames, sessionID, inputID, chunkID)
	})

	t.Run("audio", func(t *testing.T) {
		h := newInputOrderHarness(t)
		sessionID := h.startSession(t)
		conn := h.dial(t, sessionID)
		defer conn.CloseNow()
		h.waitReady(t, conn)
		frames := h.collect(t, conn)

		clip := wavClip(t)
		status, raw := h.postAudio(t, sessionID, clip)
		if status != http.StatusAccepted {
			t.Fatalf("POST audio input status = %d, want 202 (body: %s)", status, raw)
		}
		inputID, chunkID := assertStoredInputBeforeChunk(t, h.st, sessionID, audioFileName, inputOrderReply)
		assertAcceptedEventID(t, raw, inputID)
		var payload struct {
			Filename string `json:"filename"`
			MIME     string `json:"mime"`
			Size     int    `json:"size"`
		}
		events, err := h.st.ListEventsAfter(context.Background(), sessionID, inputID-1, 1)
		if err != nil {
			t.Fatalf("ListEventsAfter: %v", err)
		}
		if len(events) != 1 || events[0].ID != inputID {
			t.Fatalf("event.input id=%d missing in %s", inputID, summarizeEvents(events))
		}
		if err := json.Unmarshal([]byte(events[0].PayloadJSON), &payload); err != nil {
			t.Fatalf("decode event.input: %v (%s)", err, events[0].PayloadJSON)
		}
		if payload.Filename != audioFileName || payload.MIME != audioMIMEType || payload.Size != len(clip) {
			t.Fatalf("event.input = %+v, want filename=%s mime=%s size=%d", payload, audioFileName, audioMIMEType, len(clip))
		}
		assertSocketInputBeforeChunk(t, frames, sessionID, inputID, chunkID)
	})

	t.Run("rejects", func(t *testing.T) {
		h := newInputOrderHarness(t)
		h.startSession(t)
		clip := wavClip(t)
		h.insert(t, store.Session{
			ID:        "sess-unconnected",
			ProjectID: inputOrderProject,
			AgentID:   "missing-agent",
			ModelID:   "m1",
			Status:    string(agent.StatePausedResumable),
		})
		h.insert(t, store.Session{
			ID:           "sess-missing-folder",
			ProjectID:    inputOrderProject,
			AgentID:      inputOrderAgent,
			ModelID:      "m1",
			WorktreePath: filepath.Join(h.project, "gone"),
			Status:       string(agent.StatePausedResumable),
		})
		h.insert(t, store.Session{
			ID:        "sess-conflict",
			ProjectID: inputOrderProject,
			AgentID:   inputOrderAgent,
			ModelID:   "m1",
			Status:    string(agent.StatePausedResumable),
		})

		cases := []struct {
			name  string
			id    string
			audio bool
			want  int
		}{
			{name: "text unknown session", id: "missing-session", want: http.StatusNotFound},
			{name: "audio unknown session", id: "missing-session", audio: true, want: http.StatusNotFound},
			{name: "text unconnected agent", id: "sess-unconnected", want: http.StatusBadRequest},
			{name: "audio unconnected agent", id: "sess-unconnected", audio: true, want: http.StatusBadRequest},
			{name: "text missing folder", id: "sess-missing-folder", want: http.StatusConflict},
			{name: "audio missing folder", id: "sess-missing-folder", audio: true, want: http.StatusConflict},
			{name: "text writer conflict", id: "sess-conflict", want: http.StatusConflict},
			{name: "audio writer conflict", id: "sess-conflict", audio: true, want: http.StatusConflict},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var status int
				var raw []byte
				if tc.audio {
					status, raw = h.postAudio(t, tc.id, clip)
				} else {
					status, raw = h.postJSON(t, "/api/v1/sessions/"+tc.id+"/input", `{"text":"should-not-persist"}`)
				}
				if status != tc.want {
					t.Fatalf("status = %d, want %d (body: %s)", status, tc.want, raw)
				}
				assertNoInputRows(t, h.st, tc.id)
			})
		}
	})
}

func assertStoredInputBeforeChunk(t *testing.T, st *store.SQLiteStore, sessionID, userMarker, replyMarker string) (int64, int64) {
	t.Helper()
	events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 100)
	if err != nil {
		t.Fatalf("ListEventsAfter: %v", err)
	}
	var inputs, chunks []store.Event
	for _, ev := range events {
		switch ev.Kind {
		case "event.input":
			inputs = append(inputs, ev)
		case "event.chunk":
			chunks = append(chunks, ev)
		}
	}
	if len(inputs) != 1 || len(chunks) != 1 {
		t.Fatalf("stored events = %s, want one event.input and one event.chunk", summarizeEvents(events))
	}
	input := inputs[0]
	chunk := chunks[0]
	if !strings.Contains(input.PayloadJSON, userMarker) {
		t.Fatalf("event.input payload = %s, want %q", input.PayloadJSON, userMarker)
	}
	if !strings.Contains(chunk.PayloadJSON, replyMarker) {
		t.Fatalf("event.chunk payload = %s, want %q", chunk.PayloadJSON, replyMarker)
	}
	if input.ID >= chunk.ID {
		t.Fatalf("event.input id=%d is not strictly before event.chunk id=%d; the user message was stored after the agent reply (%s)", input.ID, chunk.ID, summarizeEvents(events))
	}
	return input.ID, chunk.ID
}

func assertAcceptedEventID(t *testing.T, raw []byte, inputID int64) {
	t.Helper()
	var accepted struct {
		AcceptedEventID int64 `json:"accepted_event_id"`
	}
	if err := json.Unmarshal(raw, &accepted); err != nil {
		t.Fatalf("decode accepted input %s: %v", raw, err)
	}
	if accepted.AcceptedEventID != inputID {
		t.Fatalf("accepted_event_id=%d, want event.input id=%d", accepted.AcceptedEventID, inputID)
	}
}

func assertSocketInputBeforeChunk(t *testing.T, log *inputOrderFrames, sessionID string, inputID, chunkID int64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		frames := log.snapshot()
		inIdx, chIdx := -1, -1
		for i, fr := range frames {
			if inIdx < 0 && fr.Type == "event.input" && fr.ID == inputID && fr.SessionID == sessionID {
				inIdx = i
			}
			if chIdx < 0 && fr.Type == "event.chunk" && fr.ID == chunkID && fr.SessionID == sessionID {
				chIdx = i
			}
		}
		if inIdx >= 0 && chIdx >= 0 {
			if inIdx > chIdx {
				t.Fatalf("open /ws received event.chunk id=%d before event.input id=%d (%s)", chunkID, inputID, summarizeFrames(frames))
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("open /ws frames %s, want event.input id=%d before event.chunk id=%d", summarizeFrames(frames), inputID, chunkID)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assertNoInputRows(t *testing.T, st *store.SQLiteStore, sessionID string) {
	t.Helper()
	events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 100)
	if err != nil {
		t.Fatalf("ListEventsAfter %s: %v", sessionID, err)
	}
	var inputs []store.Event
	for _, ev := range events {
		if ev.Kind == "event.input" {
			inputs = append(inputs, ev)
		}
	}
	if len(inputs) != 0 {
		t.Fatalf("session %s stored %s, want zero event.input rows", sessionID, summarizeEvents(inputs))
	}
}
