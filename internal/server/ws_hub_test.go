package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	wsOwner      = "alice@example.com"
	wsOriginHost = "roam.tailnet.ts.net"
	wsOrigin     = "https://" + wsOriginHost

	// 24KiB frames stay under the client read limit. A 4KiB receive window
	// accepts 105 of them before Write blocks, so 160 covers that burst.
	stalledWindowFrames = 160
	clientQueueFrames   = 256
	backpressureFrames  = stalledWindowFrames + clientQueueFrames + 32
	backpressurePad     = 24 * 1024
)

type serverFrame struct {
	Type      string `json:"type"`
	ID        int64  `json:"id"`
	SessionID string `json:"session_id"`
	Chunk     struct {
		Stream string `json:"stream"`
		Text   string `json:"text"`
	} `json:"chunk"`
}

type recordingProvider struct {
	mu      sync.Mutex
	closed  bool
	events  chan agent.AgentEvent
	replies []agent.PermissionReply
}

func newRecordingProvider() *recordingProvider {
	return &recordingProvider{events: make(chan agent.AgentEvent)}
}

func (p *recordingProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          p.events,
	}, nil
}

func (p *recordingProvider) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *recordingProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          p.events,
	}, nil
}

func (p *recordingProvider) RespondPermission(_ context.Context, _ string, reply agent.PermissionReply) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.replies = append(p.replies, reply)
	return nil
}

func (p *recordingProvider) Stop(context.Context, string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.events)
	}
	return nil
}

func (p *recordingProvider) snapshot() []agent.PermissionReply {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]agent.PermissionReply, len(p.replies))
	copy(out, p.replies)
	return out
}

type wsHarness struct {
	t        *testing.T
	st       *store.SQLiteStore
	eng      *session.SessionEngine
	provider *recordingProvider
	hub      *server.WSHub
	srv      *httptest.Server
	cookie   *http.Cookie
}

func newWSHarness(t *testing.T) *wsHarness {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		_ = st.Close()
		t.Fatalf("NewPairingService: %v", err)
	}
	provider := newRecordingProvider()
	eng := session.NewSessionEngine(session.EngineConfig{
		Store: st,
		Providers: map[string]agent.AgentProvider{
			"agt": provider,
		},
	})
	project := t.TempDir()
	if err := st.CreateProject(ctx, store.Project{
		ID:        "proj-ws",
		Name:      "WS",
		Path:      project,
		VCSType:   "git",
		UpdatedAt: 1,
	}); err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("CreateProject: %v", err)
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
	h := &wsHarness{
		t:        t,
		st:       st,
		eng:      eng,
		provider: provider,
		hub:      hub,
		srv:      srv,
		cookie:   pairTestDevice(t, pairing),
	}
	t.Cleanup(h.close)
	return h
}

func (h *wsHarness) close() {
	h.srv.Close()
	_ = h.eng.Close(context.Background())
	_ = h.st.Close()
}

func (h *wsHarness) createSession(t *testing.T, id string) {
	t.Helper()
	if err := h.st.CreateSession(context.Background(), store.Session{
		ID:        id,
		ProjectID: "proj-ws",
		AgentID:   "agt",
		ModelID:   "m1",
		Status:    "running",
		UpdatedAt: 1,
	}); err != nil {
		t.Fatalf("CreateSession(%s): %v", id, err)
	}
}

func (h *wsHarness) authHeader() http.Header {
	return http.Header{
		"Origin": {wsOrigin},
		"Cookie": {h.cookie.Name + "=" + h.cookie.Value},
	}
}

func (h *wsHarness) wsURL(sessionID string, after int64) string {
	return "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/ws?session_id=" + sessionID + "&after=" + strconv.FormatInt(after, 10)
}

func (h *wsHarness) dialConn(t *testing.T, sessionID string, after int64, header http.Header, transport http.RoundTripper) *websocket.Conn {
	t.Helper()
	opts := &websocket.DialOptions{HTTPHeader: header}
	if transport != nil {
		opts.HTTPClient = &http.Client{Transport: transport}
	}
	conn, resp, err := websocket.Dial(context.Background(), h.wsURL(sessionID, after), opts)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial session %s after %d: status %d: %v", sessionID, after, status, err)
	}
	conn.SetReadLimit(1 << 20)
	return conn
}

func (h *wsHarness) upgradeStatus(t *testing.T, header http.Header) int {
	t.Helper()
	conn, resp, err := websocket.Dial(context.Background(), h.wsURL("sess-auth", 0), &websocket.DialOptions{HTTPHeader: header})
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	if conn != nil {
		conn.SetReadLimit(1 << 20)
		_ = conn.CloseNow()
	}
	if status == 0 {
		t.Fatalf("upgrade returned no HTTP status: %v", err)
	}
	return status
}

func pairTestDevice(t *testing.T, pairing *auth.PairingService) *http.Cookie {
	t.Helper()
	token, _, err := pairing.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	body := strings.NewReader(`{"code":` + strconv.Quote(token) + `,"device_name":"Test Phone"}`)
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/pair", body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithIdentity(req.Context(), transport.WhoIsIdentity{LoginName: wsOwner}))
	rec := httptest.NewRecorder()
	pairing.HandlePair(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pair status = %d, body %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.DeviceCookieName {
			return c
		}
	}
	t.Fatal("pair did not set a device cookie")
	return nil
}

func chunkEvent(sessionID string, id, seq int64, text string) store.Event {
	payload, err := json.Marshal(map[string]string{
		"stream": "assistant",
		"text":   text,
	})
	if err != nil {
		panic(err)
	}
	return store.Event{
		ID:          id,
		SessionID:   sessionID,
		Seq:         seq,
		Kind:        "event.chunk",
		PayloadJSON: string(payload),
		CreatedAt:   1,
	}
}

func readFrame(ctx context.Context, conn *websocket.Conn) (serverFrame, error) {
	_, data, err := conn.Read(ctx)
	if err != nil {
		return serverFrame{}, err
	}
	var fr serverFrame
	if err := json.Unmarshal(data, &fr); err != nil {
		return serverFrame{}, fmt.Errorf("unmarshal %s: %w", data, err)
	}
	return fr, nil
}

func readReplay(t *testing.T, conn *websocket.Conn, n int) []serverFrame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got := make([]serverFrame, 0, n)
	for len(got) < n {
		fr, err := readFrame(ctx, conn)
		if err != nil {
			t.Fatalf("replayed %d/%d events: %v", len(got), n, err)
		}
		got = append(got, fr)
	}
	return got
}

func assertNoExtraFrame(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	fr, err := readFrame(ctx, conn)
	if err == nil {
		t.Fatalf("replay sent an extra frame type=%q id=%d", fr.Type, fr.ID)
	}
}

func assertChunk(t *testing.T, fr serverFrame, sessionID string, id int64, text string) {
	t.Helper()
	if fr.Type != "event.chunk" || fr.ID != id || fr.SessionID != sessionID || fr.Chunk.Stream != "assistant" || fr.Chunk.Text != text {
		t.Fatalf("frame type=%q id=%d session=%q stream=%q text=%q, want event.chunk id=%d session=%q text=%q",
			fr.Type, fr.ID, fr.SessionID, fr.Chunk.Stream, fr.Chunk.Text, id, sessionID, text)
	}
}

func smallReceiveWindow() *http.Transport {
	dialer := &net.Dialer{}
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			if tc, ok := c.(*net.TCPConn); ok {
				if err := tc.SetReadBuffer(4096); err != nil {
					return nil, err
				}
			}
			return c, nil
		},
	}
}

func publishReturns(t *testing.T, hub *server.WSHub, ev store.Event) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		hub.Publish(ev)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("Publish id %d blocked; a stalled client must not block the broadcast", ev.ID)
	}
}

func TestWSReconnectReplay(t *testing.T) {
	h := newWSHarness(t)
	const sessionID = "sess-replay"
	h.createSession(t, sessionID)

	ctx := context.Background()
	kept, err := h.st.AppendEvents(ctx, []store.Event{
		chunkEvent(sessionID, 0, 1, "sqlite-kept"),
	})
	if err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}
	if len(kept) != 1 || kept[0].ID == 0 {
		t.Fatalf("AppendEvents returned %+v, want one event with an id", kept)
	}
	sqliteID := kept[0].ID

	// 501 events enter the ring. Capacity 500 drops sqliteID, so a cursor of
	// sqliteID is still covered and a cursor before it is not.
	h.hub.Publish(chunkEvent(sessionID, sqliteID, sqliteID, "sqlite-kept"))
	const ringCount = 500
	for n := int64(1); n <= ringCount; n++ {
		id := sqliteID + n
		h.hub.Publish(chunkEvent(sessionID, id, id, fmt.Sprintf("ring-%d", id)))
	}
	absent, err := h.st.ListEventsAfter(ctx, sessionID, sqliteID, 10)
	if err != nil {
		t.Fatalf("ListEventsAfter(ring check): %v", err)
	}
	if len(absent) != 0 {
		t.Fatalf("ring events were written to sqlite: %+v", absent)
	}

	inside := h.dialConn(t, sessionID, sqliteID, h.authHeader(), nil)
	defer inside.CloseNow()
	gotInside := readReplay(t, inside, ringCount)
	for i, fr := range gotInside {
		wantID := sqliteID + 1 + int64(i)
		assertChunk(t, fr, sessionID, wantID, fmt.Sprintf("ring-%d", wantID))
	}
	assertNoExtraFrame(t, inside)

	older := h.dialConn(t, sessionID, sqliteID-1, h.authHeader(), nil)
	defer older.CloseNow()
	gotOlder := readReplay(t, older, 1)
	assertChunk(t, gotOlder[0], sessionID, sqliteID, "sqlite-kept")
	assertNoExtraFrame(t, older)
}

func TestWSStalledClientDoesNotBlockBroadcast(t *testing.T) {
	h := newWSHarness(t)
	const sessionID = "sess-bp"
	h.createSession(t, sessionID)
	header := h.authHeader()
	pad := strings.Repeat("x", backpressurePad)

	stalled := h.dialConn(t, sessionID, 0, header, smallReceiveWindow())
	defer stalled.CloseNow()
	fast := h.dialConn(t, sessionID, 0, header, nil)
	defer fast.CloseNow()

	frames := make(chan serverFrame, 8)
	readErr := make(chan error, 1)
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			fr, err := readFrame(ctx, fast)
			cancel()
			if err != nil {
				readErr <- err
				return
			}
			frames <- fr
		}
	}()

	for id := int64(1); id <= backpressureFrames; id++ {
		ev := chunkEvent(sessionID, id, id, pad)
		publishReturns(t, h.hub, ev)
		select {
		case fr := <-frames:
			assertChunk(t, fr, sessionID, id, pad)
		case err := <-readErr:
			t.Fatalf("fast client read id %d: %v", id, err)
		case <-time.After(2 * time.Second):
			t.Fatalf("fast client did not receive event %d; broadcast did not reach an unblocked client", id)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		fr, err := readFrame(ctx, stalled)
		if err != nil {
			t.Fatalf("stalled client did not receive resync.required: %v", err)
		}
		if fr.Type == "resync.required" {
			return
		}
	}
}

func TestWSUpgradeRejectsBadOriginAndMissingCookie(t *testing.T) {
	h := newWSHarness(t)
	h.createSession(t, "sess-auth")

	var failures []string
	mismatched := h.authHeader()
	mismatched.Set("Origin", "https://evil.example")
	if status := h.upgradeStatus(t, mismatched); status != http.StatusForbidden {
		failures = append(failures, fmt.Sprintf("mismatched Origin status = %d, want 403", status))
	}

	missingCookie := h.authHeader()
	missingCookie.Del("Cookie")
	if status := h.upgradeStatus(t, missingCookie); status != http.StatusUnauthorized {
		failures = append(failures, fmt.Sprintf("missing device cookie status = %d, want 401", status))
	}
	if len(failures) > 0 {
		t.Fatalf("upgrade auth:\n%s", strings.Join(failures, "\n"))
	}
}

func TestWSPermissionReplyAndPing(t *testing.T) {
	h := newWSHarness(t)
	useWorktree := false
	sess, err := h.eng.Create(context.Background(), session.CreateRequest{
		SessionID:   "sess-perm",
		ProjectID:   "proj-ws",
		AgentID:     "agt",
		ModelID:     "m1",
		UseWorktree: &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	const permID = "perm-ws-1"
	if err := h.eng.HandlePermissionRequest(context.Background(), sess.ID, agent.PermissionRequest{
		ID:     permID,
		Title:  "bash",
		Prompt: "Run the tests?",
	}); err != nil {
		t.Fatalf("HandlePermissionRequest: %v", err)
	}
	pending, err := h.st.GetPermissionPrompt(context.Background(), permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt: %v", err)
	}
	if pending.Status != "pending" || pending.SessionID != sess.ID {
		t.Fatalf("pending prompt = %+v, want pending for %s", pending, sess.ID)
	}

	conn := h.dialConn(t, sess.ID, 0, h.authHeader(), nil)
	defer conn.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, conn, map[string]string{
		"type":          "permission.reply",
		"permission_id": permID,
		"decision":      "allow",
	}); err != nil {
		t.Fatalf("write permission.reply: %v", err)
	}
	if err := wsjson.Write(ctx, conn, map[string]string{"type": "ping"}); err != nil {
		t.Fatalf("write ping: %v", err)
	}

	var replies []agent.PermissionReply
	deadline := time.Now().Add(time.Second)
	for {
		replies = h.provider.snapshot()
		if len(replies) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	prompt, err := h.st.GetPermissionPrompt(context.Background(), permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after reply: %v", err)
	}

	var failures []string
	if len(replies) != 1 || replies[0].PermissionID != permID || replies[0].Decision != agent.PermissionAllow || prompt.Status != string(agent.PermissionAllow) {
		failures = append(failures, fmt.Sprintf("permission.reply reached ResolvePermission %d times (prompt status %q), want one allow", len(replies), prompt.Status))
	} else {
		time.Sleep(50 * time.Millisecond)
		if again := h.provider.snapshot(); len(again) != 1 {
			failures = append(failures, fmt.Sprintf("permission.reply reached ResolvePermission %d times, want 1", len(again)))
		}
	}

	pongCtx, pongCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer pongCancel()
	var pong serverFrame
	pongErr := error(nil)
	for {
		fr, err := readFrame(pongCtx, conn)
		if err != nil {
			pongErr = err
			break
		}
		if fr.Type == "pong" {
			pong = fr
			break
		}
	}
	if pongErr != nil || pong.Type != "pong" {
		failures = append(failures, fmt.Sprintf("ping did not return pong: %v", pongErr))
	}
	if len(failures) > 0 {
		t.Fatalf("client frames:\n%s", strings.Join(failures, "\n"))
	}
}
