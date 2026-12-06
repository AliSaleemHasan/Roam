package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
)

const (
	audioModelID   = "gpt-4o-audio-preview"
	textModelID    = "gpt-4o"
	audioReplyText = "clip transcript"
	audioFileName  = "clip.wav"
	audioMIMEType  = "audio/wav"
	audioFormat    = "wav"
	audioAgentID   = "llm"
)

// TestAudioUploadForwardsClipAndStreamsReply locks the audio-capable path:
// the multipart clip is delivered to the OpenAI-compatible model as base64
// input_audio, and the model's streamed chunk comes back on the session.
func TestAudioUploadForwardsClipAndStreamsReply(t *testing.T) {
	clip := wavClip(t)
	h := newAudioHTTPHarness(t, true, audioModelID)
	sessionID := h.createSession(t, "hello")
	live := h.collectChunks(t, sessionID)

	rec := h.postAudio(t, sessionID, clip)
	if rec.status != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body: %s)", rec.status, rec.body)
	}
	body, ok := h.model.waitForAudio(t, clip, 2*time.Second)
	if !ok {
		t.Fatalf("uploaded audio was discarded: model saw %d chat request(s), none carried base64 input_audio format %s", h.model.count(), audioFormat)
	}
	assertInputAudio(t, body, clip)

	select {
	case got := <-live:
		if got != audioReplyText {
			t.Fatalf("streamed chunk = %q, want %q", got, audioReplyText)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("model reply %q was not streamed back on the session", audioReplyText)
	}
}

// TestAudioUploadRejectsTextOnlySession locks the non-audio path: a text-only
// model must answer 400 problem+json instead of accepting and dropping the clip.
func TestAudioUploadRejectsTextOnlySession(t *testing.T) {
	clip := wavClip(t)
	h := newAudioHTTPHarness(t, false, textModelID)
	sessionID := h.createSession(t, "hello")

	rec := h.postAudio(t, sessionID, clip)
	if rec.status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 problem+json so the clip is not discarded silently (body: %s)", rec.status, rec.body)
	}
	if ct := rec.header.Get("Content-Type"); !strings.HasPrefix(ct, server.ProblemContentType) {
		t.Fatalf("Content-Type = %q, want %s (body: %s)", ct, server.ProblemContentType, rec.body)
	}
	var problem server.Problem
	if err := json.Unmarshal(rec.body, &problem); err != nil {
		t.Fatalf("decode problem+json: %v (body: %s)", err, rec.body)
	}
	if problem.Status != http.StatusBadRequest {
		t.Fatalf("problem.status = %d, want 400", problem.Status)
	}
	detail := strings.ToLower(problem.Detail + " " + problem.Title)
	if !strings.Contains(detail, "audio") || !strings.Contains(detail, "support") {
		t.Fatalf("problem detail = %q, want a clear message that the model does not support audio input", problem.Detail)
	}
	if h.model.sawAudio(clip) {
		t.Fatalf("text-only model received the audio clip despite the 400")
	}
}

// TestAudioUploadPublishesInputToOpenSocket locks persistence plus live delivery:
// an already-open /ws subscriber receives the same event.input row the store kept.
func TestAudioUploadPublishesInputToOpenSocket(t *testing.T) {
	clip := wavClip(t)
	h := newAudioHTTPHarness(t, true, audioModelID)
	sessionID := h.createSession(t, "hello")

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn := h.dial(t, sessionID)
	defer conn.CloseNow()
	frames := readWSFrames(ctx, conn)

	rec := h.postAudio(t, sessionID, clip)
	if rec.status != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body: %s)", rec.status, rec.body)
	}
	var accepted struct {
		AcceptedEventID int64 `json:"accepted_event_id"`
	}
	if err := json.Unmarshal(rec.body, &accepted); err != nil || accepted.AcceptedEventID <= 0 {
		t.Fatalf("accepted_event_id missing in %s", rec.body)
	}
	stored := requireInputEvent(t, h.st, sessionID, accepted.AcceptedEventID, len(clip))

	deadline := time.After(2 * time.Second)
	for {
		select {
		case raw, ok := <-frames:
			if !ok {
				t.Fatalf("open /ws subscriber closed before event.input id=%d (stored payload %s)", stored.ID, stored.PayloadJSON)
			}
			var frame struct {
				Type      string          `json:"type"`
				ID        int64           `json:"id"`
				SessionID string          `json:"session_id"`
				Input     json.RawMessage `json:"input"`
			}
			if err := json.Unmarshal(raw, &frame); err != nil || frame.Type != "event.input" {
				continue
			}
			if frame.ID != stored.ID || frame.SessionID != sessionID {
				t.Fatalf("event.input frame id=%d session=%q, want id=%d session=%q (%s)", frame.ID, frame.SessionID, stored.ID, sessionID, raw)
			}
			assertInputMeta(t, frame.Input, len(clip))
			return
		case <-deadline:
			t.Fatalf("accepted audio upload stored event.input id=%d but the already-open /ws subscriber did not receive it", stored.ID)
		}
	}
}

type httpResult struct {
	status int
	header http.Header
	body   []byte
}

type audioHTTPHarness struct {
	t       *testing.T
	st      *store.SQLiteStore
	eng     *session.SessionEngine
	model   *modelCapture
	modelID string
	srv     *httptest.Server
	cookie  *http.Cookie
	idem    int
}

func newAudioHTTPHarness(t *testing.T, supportsAudio bool, modelID string) *audioHTTPHarness {
	t.Helper()
	ctx := context.Background()
	model := newModelCapture(t, audioReplyText)
	adapter := agent.NewOpenAIAdapter(agent.OpenAIAdapterConfig{
		BaseURL:       model.srv.URL + "/v1",
		APIKey:        "test-audio-key",
		DefaultModel:  modelID,
		SupportsAudio: supportsAudio,
	})
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		_ = st.Close()
		t.Fatalf("NewPairingService: %v", err)
	}
	eng := session.NewSessionEngine(session.EngineConfig{
		Store: st,
		Providers: map[string]agent.AgentProvider{
			audioAgentID: adapter,
		},
	})
	if err := st.CreateProject(ctx, store.Project{
		ID:   "proj-audio",
		Name: "Audio",
		Path: t.TempDir(),
	}); err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("CreateProject: %v", err)
	}
	who := &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: wsOwner}}
	hub := server.NewWSHub(server.WSHubConfig{
		Store:             st,
		Engine:            eng,
		WhoIs:             who,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
	})
	deps := server.APIDeps{
		Store:  st,
		Engine: eng,
		Providers: []config.ProviderSpec{{
			ID:            audioAgentID,
			BaseURL:       model.srv.URL + "/v1",
			Models:        []string{modelID},
			SupportsAudio: supportsAudio,
		}},
	}
	// Issue-082 is not on this branch, so APIDeps has no publisher field yet.
	// When audio input grows an exported func(store.Event) or *WSHub seam, attach the real hub.
	connectHub(&deps, hub)
	connectEnginePublisher(eng, hub.Publish)

	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             who,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
		MountAPI: func(r chi.Router) {
			server.MountHandlers(r, deps)
		},
	})
	if err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			hub.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	}))
	h := &audioHTTPHarness{
		t:       t,
		st:      st,
		eng:     eng,
		model:   model,
		modelID: modelID,
		srv:     srv,
		cookie:  pairTestDevice(t, pairing),
	}
	t.Cleanup(func() {
		srv.Close()
		_ = eng.Close(context.Background())
		_ = st.Close()
	})
	return h
}

func (h *audioHTTPHarness) createSession(t *testing.T, prompt string) string {
	t.Helper()
	body := fmt.Sprintf(`{"project_id":"proj-audio","agent_id":%q,"model_id":%q,"use_worktree":false,"initial_prompt":%q}`, audioAgentID, h.modelID, prompt)
	rec := h.do(t, http.MethodPost, "/api/v1/sessions", "application/json", strings.NewReader(body))
	if rec.status != http.StatusCreated {
		t.Fatalf("create session status = %d, want 201 (body: %s)", rec.status, rec.body)
	}
	var decoded struct {
		Session struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rec.body, &decoded); err != nil {
		t.Fatalf("decode create session: %v (body: %s)", err, rec.body)
	}
	if decoded.Session.ID == "" || decoded.Session.Status != string(agent.StateRunning) {
		t.Fatalf("created session = %+v, want a running id", decoded.Session)
	}
	return decoded.Session.ID
}

func (h *audioHTTPHarness) postAudio(t *testing.T, sessionID string, clip []byte) httpResult {
	t.Helper()
	body, contentType := multipartAudio(t, clip)
	return h.do(t, http.MethodPost, "/api/v1/sessions/"+sessionID+"/input", contentType, body)
}

func (h *audioHTTPHarness) do(t *testing.T, method, path, contentType string, body io.Reader) httpResult {
	t.Helper()
	req, err := http.NewRequest(method, h.srv.URL+path, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Origin", wsOrigin)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet {
		h.idem++
		req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("audio-idem-%d", h.idem))
	}
	if h.cookie != nil {
		req.AddCookie(h.cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}
	return httpResult{status: resp.StatusCode, header: resp.Header.Clone(), body: payload}
}

func (h *audioHTTPHarness) collectChunks(t *testing.T, sessionID string) <-chan string {
	t.Helper()
	sub, unsub, err := h.eng.Subscribe(sessionID)
	if err != nil {
		t.Fatalf("Subscribe(%s): %v", sessionID, err)
	}
	t.Cleanup(unsub)
	out := make(chan string, 4)
	go func() {
		for ev := range sub {
			if ev.Kind != string(agent.EventChunk) || ev.Event.Chunk == nil {
				continue
			}
			if ev.Event.Chunk.Stream == "assistant" && ev.Event.Chunk.Text == audioReplyText {
				out <- ev.Event.Chunk.Text
				return
			}
		}
	}()
	return out
}

func (h *audioHTTPHarness) dial(t *testing.T, sessionID string) *websocket.Conn {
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
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial /ws session %s: status %d: %v", sessionID, status, err)
	}
	conn.SetReadLimit(1 << 20)
	return conn
}

type modelCapture struct {
	srv   *httptest.Server
	reply string

	mu     sync.Mutex
	bodies [][]byte
	audio  chan struct{}
}

func newModelCapture(t *testing.T, reply string) *modelCapture {
	t.Helper()
	c := &modelCapture{
		reply: reply,
		audio: make(chan struct{}, 1),
	}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		c.add(body)
		text := "ready"
		if bytes.Contains(body, []byte(`"input_audio"`)) {
			text = c.reply
			select {
			case c.audio <- struct{}{}:
			default:
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\n", text)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *modelCapture) add(body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bodies = append(c.bodies, append([]byte(nil), body...))
}

func (c *modelCapture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.bodies)
}

func (c *modelCapture) sawAudio(clip []byte) bool {
	want := base64.StdEncoding.EncodeToString(clip)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, body := range c.bodies {
		if requestHasInputAudio(body, want, audioFormat) {
			return true
		}
	}
	return false
}

func (c *modelCapture) waitForAudio(t *testing.T, clip []byte, d time.Duration) ([]byte, bool) {
	t.Helper()
	if body, ok := c.audioBody(clip); ok {
		return body, true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-c.audio:
	case <-timer.C:
		return nil, false
	}
	return c.audioBody(clip)
}

func (c *modelCapture) audioBody(clip []byte) ([]byte, bool) {
	want := base64.StdEncoding.EncodeToString(clip)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, body := range c.bodies {
		if requestHasInputAudio(body, want, audioFormat) {
			return append([]byte(nil), body...), true
		}
	}
	return nil, false
}

func requestHasInputAudio(body []byte, wantB64, format string) bool {
	var req struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return false
	}
	for _, msg := range req.Messages {
		var parts []struct {
			Type       string `json:"type"`
			InputAudio *struct {
				Data   string `json:"data"`
				Format string `json:"format"`
			} `json:"input_audio"`
		}
		if err := json.Unmarshal(msg.Content, &parts); err != nil {
			continue
		}
		for _, part := range parts {
			if part.Type == "input_audio" && part.InputAudio != nil &&
				part.InputAudio.Data == wantB64 && part.InputAudio.Format == format {
				return true
			}
		}
	}
	return false
}

func assertInputAudio(t *testing.T, body, clip []byte) {
	t.Helper()
	want := base64.StdEncoding.EncodeToString(clip)
	if !requestHasInputAudio(body, want, audioFormat) {
		t.Fatalf("chat completion did not contain input_audio data=%s format=%s (body: %s)", want, audioFormat, truncate(body, 500))
	}
}

func requireInputEvent(t *testing.T, st store.Store, sessionID string, id int64, size int) store.Event {
	t.Helper()
	events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 100)
	if err != nil {
		t.Fatalf("ListEventsAfter: %v", err)
	}
	for _, ev := range events {
		if ev.ID != id {
			continue
		}
		if ev.Kind != "event.input" || ev.SessionID != sessionID {
			t.Fatalf("stored event id=%d kind=%q session=%q, want event.input %s", ev.ID, ev.Kind, ev.SessionID, sessionID)
		}
		assertInputMeta(t, json.RawMessage(ev.PayloadJSON), size)
		return ev
	}
	t.Fatalf("event.input id=%d was not stored for session %s (%d events)", id, sessionID, len(events))
	return store.Event{}
}

func assertInputMeta(t *testing.T, raw json.RawMessage, size int) {
	t.Helper()
	var meta struct {
		Filename string `json:"filename"`
		MIME     string `json:"mime"`
		Size     int    `json:"size"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("decode event.input payload: %v (%s)", err, raw)
	}
	if meta.Filename != audioFileName || meta.MIME != audioMIMEType || meta.Size != size {
		t.Fatalf("event.input = %+v, want filename=%s mime=%s size=%d", meta, audioFileName, audioMIMEType, size)
	}
}

func multipartAudio(t *testing.T, clip []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="audio"; filename="`+audioFileName+`"`)
	header.Set("Content-Type", audioMIMEType)
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("create audio part: %v", err)
	}
	if _, err := part.Write(clip); err != nil {
		t.Fatalf("write audio part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buf, writer.FormDataContentType()
}

func wavClip(t *testing.T) []byte {
	t.Helper()
	const (
		channels   = 1
		sampleRate = 8000
		bits       = 16
	)
	samples := []int16{0, 1600, 8000, 16000, 8000, 1600, -1600, -8000}
	dataBytes := len(samples) * 2
	var buf bytes.Buffer
	write := func(v any) {
		t.Helper()
		if err := binary.Write(&buf, binary.LittleEndian, v); err != nil {
			t.Fatalf("write wav: %v", err)
		}
	}
	buf.WriteString("RIFF")
	write(uint32(36 + dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	write(uint32(16))
	write(uint16(1))
	write(uint16(channels))
	write(uint32(sampleRate))
	write(uint32(sampleRate * channels * bits / 8))
	write(uint16(channels * bits / 8))
	write(uint16(bits))
	buf.WriteString("data")
	write(uint32(dataBytes))
	for _, sample := range samples {
		write(sample)
	}
	return buf.Bytes()
}

func readWSFrames(ctx context.Context, conn *websocket.Conn) <-chan []byte {
	out := make(chan []byte, 16)
	go func() {
		defer close(out)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			out <- append([]byte(nil), data...)
		}
	}()
	return out
}

func connectHub(deps *server.APIDeps, hub *server.WSHub) {
	if deps == nil || hub == nil {
		return
	}
	dv := reflect.ValueOf(deps).Elem()
	publish := reflect.ValueOf(hub.Publish)
	hubVal := reflect.ValueOf(hub)
	batchType := reflect.TypeOf(func([]store.Event) {})
	for i := 0; i < dv.NumField(); i++ {
		f := dv.Field(i)
		if !f.CanSet() {
			continue
		}
		switch {
		case f.Kind() == reflect.Func && f.Type() == publish.Type():
			f.Set(publish)
		case f.Kind() == reflect.Func && f.Type() == batchType:
			f.Set(reflect.ValueOf(func(events []store.Event) {
				for _, ev := range events {
					hub.Publish(ev)
				}
			}))
		case f.Kind() == reflect.Pointer && f.Type() == hubVal.Type():
			f.Set(hubVal)
		}
	}
}

func connectEnginePublisher(eng *session.SessionEngine, publish func(store.Event)) {
	if eng == nil || publish == nil {
		return
	}
	v := reflect.ValueOf(eng)
	pubType := reflect.TypeOf(publish)
	for i := 0; i < v.NumMethod(); i++ {
		m := v.Method(i)
		if m.Type().NumIn() == 1 && m.Type().NumOut() == 0 && m.Type().In(0) == pubType {
			m.Call([]reflect.Value{reflect.ValueOf(publish)})
		}
	}
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}
