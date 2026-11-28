package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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

	deviceIDBytes       = 16
	maxPairRequestBytes = 4096
)

type deviceContextKey struct{}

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
	Store          PairingStore
	Now            func() time.Time
	RateLimit      int
	RateWindow     time.Duration
	CookieName     string
	InsecureCookie bool
}

// PairingService manages single-use QR pairing tokens, device cookie issuance,
// rate limiting for POST /api/v1/pair, and device cookie authentication.
//
// Plaintext pairing tokens and device cookies are 32-byte crypto/rand values
// encoded with base64.RawURLEncoding. Only their lowercase hex-encoded SHA-256
// digests are persisted in PairingStore.
type PairingService struct {
	store          PairingStore
	now            func() time.Time
	cookieName     string
	insecureCookie bool
	limiter        *slidingWindowLimiter
}

// NewPairingService constructs a PairingService from cfg.
func NewPairingService(cfg PairingConfig) (*PairingService, error) {
	if cfg.Store == nil {
		return nil, errors.New("auth: pairing store must not be nil")
	}

	now := cfg.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	rateLimit := cfg.RateLimit
	if rateLimit <= 0 {
		rateLimit = DefaultPairRateLimit
	}

	rateWindow := cfg.RateWindow
	if rateWindow <= 0 {
		rateWindow = DefaultPairRateWindow
	}

	cookieName := strings.TrimSpace(cfg.CookieName)
	if cookieName == "" {
		cookieName = DeviceCookieName
	}

	return &PairingService{
		store:          cfg.Store,
		now:            now,
		cookieName:     cookieName,
		insecureCookie: cfg.InsecureCookie,
		limiter:        newSlidingWindowLimiter(rateLimit, rateWindow, now),
	}, nil
}

// GenerateToken creates a 32-byte crypto/rand pairing token with a 5-minute TTL
// and persists only its lowercase hex-encoded SHA-256 hash in the store.
func (s *PairingService) GenerateToken(ctx context.Context) (string, time.Time, error) {
	token, err := generateSecretToken(PairingTokenBytes)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("generate pairing token: %w", err)
	}

	expiresAt := s.now().UTC().Add(PairingTokenTTL)
	if err := s.store.CreatePairingToken(ctx, store.PairingToken{
		TokenHash: hashSecret(token),
		ExpiresAt: expiresAt.Unix(),
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("persist pairing token: %w", err)
	}

	return token, expiresAt, nil
}

type pairRequest struct {
	Code       string `json:"code"`
	DeviceName string `json:"device_name"`
}

type pairResponse struct {
	DeviceID      string `json:"device_id"`
	TailscaleUser string `json:"tailscale_user"`
}

// HandlePair serves POST /api/v1/pair: enforces the 5 req/min rate limit,
// atomically burns the single-use pairing token, persists a paired device,
// sets an HttpOnly; SameSite=Strict 30-day cookie (Secure unless InsecureCookie
// is set), and returns JSON {"device_id": ..., "tailscale_user": ...}.
func (s *PairingService) HandlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !s.limiter.Allow(clientIPKey(r.RemoteAddr)) {
		http.Error(w, "too many pairing attempts", http.StatusTooManyRequests)
		return
	}

	var req pairRequest
	body := http.MaxBytesReader(w, r.Body, maxPairRequestBytes)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	code := strings.TrimSpace(req.Code)
	if code == "" {
		http.Error(w, "This link has no pairing code. In the roam up terminal, open the line that contains /pair/ or scan that QR.", http.StatusUnauthorized)
		return
	}

	if err := s.store.ConsumePairingToken(r.Context(), hashSecret(code)); err != nil {
		if errors.Is(err, store.ErrTokenInvalid) {
			http.Error(w, "This pairing code is expired or already used. It lasts 5 minutes and works once. Run roam up again and open the new link once. Refreshing this page uses it up.", http.StatusUnauthorized)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	deviceID, err := generateDeviceID()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	cookieSecret, err := generateSecretToken(PairingTokenBytes)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	id, _ := IdentityFromContext(r.Context())
	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceName == "" {
		deviceName = "Paired Device"
	}

	expiresAt := s.now().UTC().Add(DeviceCookieTTL)
	if err := s.store.CreateDevice(r.Context(), store.Device{
		ID:            deviceID,
		Name:          deviceName,
		TailscaleUser: id.LoginName,
		CookieHash:    hashSecret(cookieSecret),
		ExpiresAt:     expiresAt.Unix(),
	}); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    cookieSecret,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(DeviceCookieTTL.Seconds()),
		Secure:   !s.insecureCookie,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(pairResponse{
		DeviceID:      deviceID,
		TailscaleUser: id.LoginName,
	})
}

// RequireDeviceCookie verifies the paired device cookie against the store on
// every request, rejecting missing, unknown, revoked, or expired cookies with
// 401 Unauthorized.
func (s *PairingService) RequireDeviceCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.cookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		device, err := s.store.GetDeviceByCookieHash(r.Context(), hashSecret(cookie.Value))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		if device.RevokedAt != nil || device.ExpiresAt <= s.now().UTC().Unix() {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r.WithContext(withDevice(r.Context(), device)))
	})
}

func withDevice(ctx context.Context, d store.Device) context.Context {
	return context.WithValue(ctx, deviceContextKey{}, d)
}

// DeviceFromContext retrieves the authenticated store.Device from ctx.
func DeviceFromContext(ctx context.Context) (store.Device, bool) {
	if ctx == nil {
		return store.Device{}, false
	}
	d, ok := ctx.Value(deviceContextKey{}).(store.Device)
	return d, ok
}

func generateSecretToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func generateDeviceID() (string, error) {
	buf := make([]byte, deviceIDBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return "dev_" + hex.EncodeToString(buf), nil
}

func hashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
