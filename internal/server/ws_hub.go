package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/coder/websocket"
)

const clientQueueSize = 256

var (
	pongFrame   = []byte(`{"type":"pong"}`)
	resyncFrame = []byte(`{"type":"resync.required"}`)
)

// WSHubConfig is the process boundary for GET /ws.
type WSHubConfig struct {
	Store             store.Store
	Engine            *session.SessionEngine
	WhoIs             transport.WhoIsClient
	OwnerLogin        string
	Pairing           *auth.PairingService
	AllowedOriginHost string
}

// WSHub is the session websocket fan-out.
type WSHub struct {
	cfg     WSHubConfig
	mu      sync.Mutex
	rings   map[string]*RingBuffer
	clients map[string][]*wsClient
}

type wsClient struct {
	conn            *websocket.Conn
	send            chan []byte
	replay          [][]byte
	stop            chan struct{}
	overflow        atomic.Bool
	replayTruncated bool
	once            sync.Once
}

type clientMessage struct {
	Type         string `json:"type"`
	PermissionID string `json:"permission_id"`
	Decision     string `json:"decision"`
}

func NewWSHub(cfg WSHubConfig) *WSHub {
	return &WSHub{
		cfg:     cfg,
		rings:   make(map[string]*RingBuffer),
		clients: make(map[string][]*wsClient),
	}
}

// Publish records ev for replay and fan-out.
func (h *WSHub) Publish(ev store.Event) {
	frame, frameErr := marshalEventFrame(ev)
	h.mu.Lock()
	h.ringForLocked(ev.SessionID).Append(ev)
	targets := append([]*wsClient(nil), h.clients[ev.SessionID]...)
	h.mu.Unlock()
	if frameErr != nil {
		return
	}
	for _, c := range targets {
		c.enqueue(frame)
	}
}

func (h *WSHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" {
		http.NotFound(w, r)
		return
	}
	h.upgradeHandler().ServeHTTP(w, r)
}

func (h *WSHub) upgradeHandler() http.Handler {
	if h.cfg.Pairing == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		})
	}
	var next http.Handler = http.HandlerFunc(h.serveAuthorized)
	next = auth.OriginMiddleware(h.cfg.AllowedOriginHost)(next)
	next = h.cfg.Pairing.RequireDeviceCookie(next)
	next = auth.WhoIsMiddleware(h.cfg.WhoIs, h.cfg.OwnerLogin)(next)
	return next
}

func (h *WSHub) serveAuthorized(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	after, ok := parseAfter(r)
	if !ok {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	conn, err := websocket.Accept(sendLimitWriter{ResponseWriter: w}, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}

	c := newWSClient(conn)
	h.mu.Lock()
	events, hit := h.ringForLocked(sessionID).After(after)
	h.addClientLocked(sessionID, c)
	h.mu.Unlock()
	defer h.removeClient(sessionID, c)
	defer c.shutdown()

	if !hit {
		if h.cfg.Store == nil {
			return
		}
		events, err = h.cfg.Store.ListEventsAfter(context.Background(), sessionID, after, ringCapacity)
		if err != nil {
			return
		}
		c.replayTruncated = len(events) == ringCapacity
	}
	c.replay = framesFor(events)
	if len(c.replay) == 0 {
		c.replayTruncated = false
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		c.writeLoop()
	}()
	go func() {
		defer wg.Done()
		h.forwardLive(ctx, sessionID, c)
	}()

	h.readLoop(sessionID, c)
	cancel()
	c.shutdown()
	wg.Wait()
}

func (h *WSHub) forwardLive(ctx context.Context, sessionID string, c *wsClient) {
	if h.cfg.Engine == nil {
		return
	}
	ch, unsub, err := h.cfg.Engine.Subscribe(sessionID)
	if err != nil {
		return
	}
	defer unsub()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			frame, err := marshalEventFrame(store.Event{
				ID:          ev.Seq,
				SessionID:   ev.SessionID,
				Seq:         ev.Seq,
				Kind:        ev.Kind,
				PayloadJSON: ev.PayloadJSON,
				CreatedAt:   ev.CreatedAt,
			})
			if err != nil {
				continue
			}
			c.enqueue(frame)
		}
	}
}

func (h *WSHub) readLoop(sessionID string, c *wsClient) {
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		h.handleClientFrame(sessionID, c, data)
	}
}

func (h *WSHub) handleClientFrame(sessionID string, c *wsClient, data []byte) {
	var msg clientMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	switch msg.Type {
	case "ping":
		c.enqueue(pongFrame)
	case "permission.reply":
		if h.cfg.Engine == nil {
			return
		}
		_ = h.cfg.Engine.ResolvePermission(context.Background(), sessionID, msg.PermissionID, agent.PermissionDecision(msg.Decision))
	}
}

func (h *WSHub) addClientLocked(sessionID string, c *wsClient) {
	h.clients[sessionID] = append(h.clients[sessionID], c)
}

func (h *WSHub) removeClient(sessionID string, c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.clients[sessionID]
	for i, cur := range list {
		if cur != c {
			continue
		}
		h.clients[sessionID] = append(list[:i], list[i+1:]...)
		break
	}
	if len(h.clients[sessionID]) == 0 {
		delete(h.clients, sessionID)
	}
}

func (h *WSHub) ringForLocked(sessionID string) *RingBuffer {
	ring := h.rings[sessionID]
	if ring == nil {
		ring = NewRingBuffer(ringCapacity)
		h.rings[sessionID] = ring
	}
	return ring
}

func newWSClient(conn *websocket.Conn) *wsClient {
	return &wsClient{
		conn: conn,
		send: make(chan []byte, clientQueueSize),
		stop: make(chan struct{}),
	}
}

func (c *wsClient) enqueue(frame []byte) {
	if c.overflow.Load() {
		return
	}
	select {
	case c.send <- frame:
	default:
		c.overflow.Store(true)
	}
}

func (c *wsClient) shutdown() {
	c.once.Do(func() {
		close(c.stop)
		_ = c.conn.CloseNow()
	})
}

func (c *wsClient) writeLoop() {
	for _, frame := range c.replay {
		if c.overflow.Load() {
			c.writeResync()
			return
		}
		if err := c.conn.Write(context.Background(), websocket.MessageText, frame); err != nil {
			return
		}
	}
	if c.replayTruncated {
		c.writeResync()
		return
	}
	for {
		if c.overflow.Load() {
			c.writeResync()
			return
		}
		select {
		case <-c.stop:
			return
		case frame := <-c.send:
			if c.overflow.Load() {
				c.writeResync()
				return
			}
			if err := c.conn.Write(context.Background(), websocket.MessageText, frame); err != nil {
				return
			}
		}
	}
}

func (c *wsClient) writeResync() {
	_ = c.conn.Write(context.Background(), websocket.MessageText, resyncFrame)
}

type sendLimitWriter struct {
	http.ResponseWriter
}

func (w sendLimitWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("websocket upgrade is unavailable")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, nil, err
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetWriteBuffer(32 * 1024)
		limitUnsent(tcp)
	}
	return conn, rw, nil
}

func parseAfter(r *http.Request) (int64, bool) {
	raw := r.URL.Query().Get("after")
	if raw == "" {
		return 0, true
	}
	after, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return after, true
}

func framesFor(events []store.Event) [][]byte {
	frames := make([][]byte, 0, len(events))
	for _, ev := range events {
		frame, err := marshalEventFrame(ev)
		if err != nil {
			continue
		}
		frames = append(frames, frame)
	}
	return frames
}

func marshalEventFrame(ev store.Event) ([]byte, error) {
	payload := strings.TrimSpace(ev.PayloadJSON)
	if payload == "" || !json.Valid([]byte(payload)) {
		payload = "{}"
	}
	body := map[string]any{
		"type":       ev.Kind,
		"id":         ev.ID,
		"session_id": ev.SessionID,
	}
	if field, ok := strings.CutPrefix(ev.Kind, "event."); ok && field != "" {
		body[field] = json.RawMessage(payload)
	}
	return json.Marshal(body)
}
