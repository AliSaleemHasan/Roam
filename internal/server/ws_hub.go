package server

import (
	"context"
	"net/http"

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

// WSHub is the session websocket fan-out. The stub accepts a connection and does not replay or broadcast.
type WSHub struct {
	cfg WSHubConfig
}

func NewWSHub(cfg WSHubConfig) *WSHub {
	return &WSHub{cfg: cfg}
}

// Publish records ev for replay and fan-out. The stub discards it.
func (h *WSHub) Publish(store.Event) {}

func (h *WSHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	go func() {
		defer conn.Close(websocket.StatusInternalError, "websocket hub is not implemented")
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()
}
