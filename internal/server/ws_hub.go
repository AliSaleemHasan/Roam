package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/coder/websocket"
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
	cfg   WSHubConfig
	mu    sync.Mutex
	rings map[string]*RingBuffer
}

func NewWSHub(cfg WSHubConfig) *WSHub {
	return &WSHub{
		cfg:   cfg,
		rings: make(map[string]*RingBuffer),
	}
}

// Publish records ev for replay and fan-out.
func (h *WSHub) Publish(ev store.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ringForLocked(ev.SessionID).Append(ev)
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
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	events, err := h.eventsAfter(sessionID, after)
	if err != nil {
		return
	}
	for _, ev := range events {
		frame, err := marshalEventFrame(ev)
		if err != nil {
			return
		}
		if err := conn.Write(context.Background(), websocket.MessageText, frame); err != nil {
			return
		}
	}
	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		h.handleClientFrame(sessionID, conn, data)
	}
}

func (h *WSHub) handleClientFrame(sessionID string, conn *websocket.Conn, data []byte) {
	var msg struct {
		Type         string `json:"type"`
		PermissionID string `json:"permission_id"`
		Decision     string `json:"decision"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	switch msg.Type {
	case "ping":
		_ = conn.Write(context.Background(), websocket.MessageText, []byte(`{"type":"pong"}`))
	case "permission.reply":
		if h.cfg.Engine == nil {
			return
		}
		_ = h.cfg.Engine.ResolvePermission(context.Background(), sessionID, msg.PermissionID, agent.PermissionDecision(msg.Decision))
	}
}

func (h *WSHub) eventsAfter(sessionID string, after int64) ([]store.Event, error) {
	h.mu.Lock()
	events, ok := h.ringForLocked(sessionID).After(after)
	h.mu.Unlock()
	if ok {
		return events, nil
	}
	if h.cfg.Store == nil {
		return nil, nil
	}
	return h.cfg.Store.ListEventsAfter(context.Background(), sessionID, after, ringCapacity)
}

func (h *WSHub) ringForLocked(sessionID string) *RingBuffer {
	ring := h.rings[sessionID]
	if ring == nil {
		ring = NewRingBuffer(ringCapacity)
		h.rings[sessionID] = ring
	}
	return ring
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
