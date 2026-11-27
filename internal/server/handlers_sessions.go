package server

import (
	"github.com/go-chi/chi/v5"
)

func mountSessionHandlers(r chi.Router) {
	r.Get("/sessions", notImplemented)
	r.Post("/sessions", notImplemented)
	r.Get("/sessions/{id}", notImplemented)
	r.Post("/sessions/{id}/input", notImplemented)
	r.Post("/sessions/{id}/resume", notImplemented)
	r.Post("/sessions/{id}/handoff", notImplemented)
	r.Post("/sessions/{id}/permission/{perm_id}", notImplemented)
	r.Post("/sessions/{id}/stop", notImplemented)
}
