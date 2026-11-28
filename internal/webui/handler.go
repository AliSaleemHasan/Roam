package webui

import (
	"io/fs"
	"net/http"
)

// Config selects the PWA filesystem and the optional Vite dev proxy.
type Config struct {
	// FS is the PWA tree (index.html, assets, and precompressed siblings).
	FS fs.FS
	// DevProxy is the Vite origin, such as http://127.0.0.1:5173.
	// Empty serves FS. When set, non-API routes are reverse-proxied and /api is not.
	DevProxy string
}

// NewHandler serves the PWA described by cfg.
func NewHandler(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotImplemented)
	})
}
