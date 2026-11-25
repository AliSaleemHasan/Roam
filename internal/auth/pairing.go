package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	// DeviceCookieName is the HTTP cookie carrying the paired device secret.
	DeviceCookieName = "roam_device"
	// PairingTokenBytes is the raw entropy size in bytes for generated pairing tokens.
	PairingTokenBytes = 32
	// PairingTokenTTL is the lifetime of a single-use QR pairing token.
	PairingTokenTTL = 5 * time.Minute
	// DeviceCookieTTL is the lifetime of an issued device session cookie.
	DeviceCookieTTL = 30 * 24 * time.Hour
	// DefaultPairRateLimit is the maximum /api/v1/pair requests allowed per window.
	DefaultPairRateLimit = 5
	// DefaultPairRateWindow is the rate-limiting window for /api/v1/pair.
	DefaultPairRateWindow = time.Minute
)

var ErrNotImplemented = errors.New("auth: not implemented")

// PairingStore is the persistence subset required by PairingService.
// *store.SQLiteStore satisfies this interface directly.
type PairingStore interface {
	CreatePairingToken(ctx context.Context, token store.PairingToken) error
	ConsumePairingToken(ctx context.Context, tokenHash string) error
	CreateDevice(ctx context.Context, d store.Device) error
	GetDeviceByCookieHash(ctx context.Context, cookieHash string) (store.Device, error)
}

// PairingConfig configures PairingService.
type PairingConfig struct {
	Store      PairingStore
	Now        func() time.Time
	RateLimit  int
	RateWindow time.Duration
	CookieName string
}

// PairingService manages single-use QR pairing tokens, device cookie issuance,
// rate limiting for POST /api/v1/pair, and device cookie authentication.
//
// Plaintext pairing tokens and device cookies are 32-byte crypto/rand values
// encoded with base64.RawURLEncoding. Only their lowercase hex-encoded SHA-256
// digests are persisted in PairingStore.
type PairingService struct{}

// NewPairingService constructs a PairingService from cfg.
func NewPairingService(cfg PairingConfig) (*PairingService, error) {
	return &PairingService{}, nil
}

// GenerateToken creates a 32-byte crypto/rand pairing token with a 5-minute TTL
// and persists only its lowercase hex-encoded SHA-256 hash in the store.
func (s *PairingService) GenerateToken(ctx context.Context) (string, time.Time, error) {
	return "", time.Time{}, ErrNotImplemented
}

// HandlePair serves POST /api/v1/pair: enforces the 5 req/min rate limit,
// atomically burns the single-use pairing token, persists a paired device,
// sets an HttpOnly; Secure; SameSite=Strict 30-day cookie, and returns JSON
// {"device_id": ..., "tailscale_user": ...}.
func (s *PairingService) HandlePair(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}

// RequireDeviceCookie verifies the paired device cookie against the store on
// every request, rejecting missing, unknown, revoked, or expired cookies with
// 401 Unauthorized.
func (s *PairingService) RequireDeviceCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})
}

// DeviceFromContext retrieves the authenticated store.Device from ctx.
func DeviceFromContext(ctx context.Context) (store.Device, bool) {
	return store.Device{}, false
}
