package server

import (
	"net/http"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/go-chi/chi/v5"
)

const (
	// DefaultMaxJSONBodyBytes is the default request body cap for JSON requests.
	DefaultMaxJSONBodyBytes int64 = 1 << 20
	// DefaultMaxMultipartBodyBytes is the default request body cap for multipart uploads (15 MiB).
	DefaultMaxMultipartBodyBytes int64 = 15 << 20
)

// MeResponse is the JSON payload returned by GET /api/v1/me.
type MeResponse struct {
	DeviceID      string `json:"device_id"`
	TailscaleUser string `json:"tailscale_user"`
	PairedAt      int64  `json:"paired_at"`
}

// RouterConfig configures the core chi HTTP router.
type RouterConfig struct {
	Store                 store.Store
	WhoIs                 transport.WhoIsClient
	OwnerLogin            string
	Pairing               *auth.PairingService
	AllowedOriginHost     string
	MaxJSONBodyBytes      int64
	MaxMultipartBodyBytes int64

	// MountAPI registers additional authenticated /api/v1 routes inside the
	// WhoIs + Cookie + Origin + Idempotency middleware group.
	MountAPI func(r chi.Router)
}

// BodyLimitMiddleware caps incoming JSON and multipart request bodies and fails
// fast with a 413 RFC 9457 application/problem+json response when exceeded.
func BodyLimitMiddleware(maxJSONBytes, maxMultipartBytes int64) func(http.Handler) http.Handler {
	// Stub for TDD Red phase.
	return func(next http.Handler) http.Handler {
		return next
	}
}

// NewRouter constructs the core chi REST router wired with RequestID, Recoverer,
// body caps, WhoIs, device cookie, Origin, Idempotency-Key, GET /healthz,
// POST /api/v1/pair, and GET /api/v1/me.
func NewRouter(cfg RouterConfig) (chi.Router, error) {
	// Stub for TDD Red phase.
	return chi.NewRouter(), nil
}
