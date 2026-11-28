package auth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
)

type stubWhoIsClient struct {
	identity transport.WhoIsIdentity
	err      error
	gotAddr  string
}

func (s *stubWhoIsClient) WhoIs(_ context.Context, remoteAddr string) (transport.WhoIsIdentity, error) {
	s.gotAddr = remoteAddr
	if s.err != nil {
		return transport.WhoIsIdentity{}, s.err
	}
	return s.identity, nil
}

func openTestStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("store.Open(:memory:): %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return st
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newPairRequest(t *testing.T, code, deviceName, ownerLogin string) *http.Request {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"code":        code,
		"device_name": deviceName,
	})
	if err != nil {
		t.Fatalf("marshal pair request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://roam.ts.net/api/v1/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if ownerLogin != "" {
		req = req.WithContext(auth.WithIdentity(req.Context(), transport.WhoIsIdentity{
			LoginName: ownerLogin,
		}))
	}
	return req
}

func TestWhoIsMiddleware_RejectsUnauthorizedCallers(t *testing.T) {
	const owner = "alice@example.com"

	tests := []struct {
		name   string
		client *stubWhoIsClient
	}{
		{
			name: "non_owner_user",
			client: &stubWhoIsClient{
				identity: transport.WhoIsIdentity{LoginName: "bob@example.com"},
			},
		},
		{
			name: "shared_node",
			client: &stubWhoIsClient{
				identity: transport.WhoIsIdentity{LoginName: owner, IsShared: true},
			},
		},
		{
			name: "tagged_node",
			client: &stubWhoIsClient{
				identity: transport.WhoIsIdentity{LoginName: owner, IsTagged: true},
			},
		},
		{
			name: "whois_lookup_error_fail_closed",
			client: &stubWhoIsClient{
				err: errors.New("tailscaled unreachable"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			handler := auth.WhoIsMiddleware(tc.client, owner)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
			req.RemoteAddr = "100.64.0.10:54321"
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}
			if nextCalled {
				t.Fatal("next handler was invoked for unauthorized caller")
			}
		})
	}
}

func TestWhoIsMiddleware_AllowsValidOwner(t *testing.T) {
	const owner = "alice@example.com"
	client := &stubWhoIsClient{
		identity: transport.WhoIsIdentity{
			LoginName: owner,
			IsShared:  false,
			IsTagged:  false,
		},
	}

	var (
		nextCalled bool
		gotID      transport.WhoIsIdentity
		hasID      bool
	)
	handler := auth.WhoIsMiddleware(client, owner)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		gotID, hasID = auth.IdentityFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
	req.RemoteAddr = "100.64.0.20:44444"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !nextCalled {
		t.Fatal("next handler was not invoked for valid owner")
	}
	if client.gotAddr != req.RemoteAddr {
		t.Fatalf("WhoIs remoteAddr = %q, want %q", client.gotAddr, req.RemoteAddr)
	}
	if !hasID || gotID.LoginName != owner {
		t.Fatalf("IdentityFromContext = (%+v, %v), want LoginName=%q", gotID, hasID, owner)
	}
}

func TestPairingService_GenerateTokenPersistsSHA256AndTTL(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().UTC().Truncate(time.Second)

	svc, err := auth.NewPairingService(auth.PairingConfig{
		Store: st,
		Now:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	tok1, exp1, err := svc.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken #1: %v", err)
	}
	tok2, _, err := svc.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken #2: %v", err)
	}

	if tok1 == tok2 {
		t.Fatal("GenerateToken returned duplicate tokens")
	}

	raw, err := base64.RawURLEncoding.DecodeString(tok1)
	if err != nil {
		t.Fatalf("token is not valid base64.RawURLEncoding: %v", err)
	}
	if len(raw) != auth.PairingTokenBytes {
		t.Fatalf("decoded token length = %d bytes, want %d", len(raw), auth.PairingTokenBytes)
	}

	wantExp := now.Add(auth.PairingTokenTTL)
	if !exp1.Equal(wantExp) {
		t.Fatalf("expiresAt = %v, want %v", exp1, wantExp)
	}

	wantHash := sha256Hex(tok1)
	var storedHash string
	var storedExp int64
	var usedAt *int64
	err = st.DB().QueryRowContext(
		context.Background(),
		`SELECT token_hash, expires_at, used_at FROM pairing_tokens WHERE token_hash = ?`,
		wantHash,
	).Scan(&storedHash, &storedExp, &usedAt)
	if err != nil {
		t.Fatalf("expected SHA-256 hash %q in pairing_tokens: %v", wantHash, err)
	}
	if storedHash == tok1 {
		t.Fatal("plaintext token was stored instead of SHA-256 hash")
	}
	if storedExp != wantExp.Unix() {
		t.Fatalf("stored expires_at = %d, want %d", storedExp, wantExp.Unix())
	}
	if usedAt != nil {
		t.Fatalf("fresh token used_at = %v, want nil", *usedAt)
	}
}

func TestPairingService_PairSuccessSetsSecureCookieAndBurnsToken(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().UTC().Truncate(time.Second)

	svc, err := auth.NewPairingService(auth.PairingConfig{
		Store: st,
		Now:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	token, _, err := svc.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	rec := httptest.NewRecorder()
	svc.HandlePair(rec, newPairRequest(t, token, "iPhone 16", "alice@example.com"))

	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/pair status = %d, want 200 or 201 (body: %s)", rec.Code, rec.Body.String())
	}

	var pairCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.DeviceCookieName {
			pairCookie = c
			break
		}
	}
	if pairCookie == nil {
		t.Fatalf("missing %q cookie in Set-Cookie header", auth.DeviceCookieName)
	}
	if pairCookie.Value == "" {
		t.Fatal("issued device cookie has empty value")
	}
	if !pairCookie.HttpOnly {
		t.Fatal("device cookie must be HttpOnly")
	}
	if !pairCookie.Secure {
		t.Fatal("device cookie must be Secure")
	}
	if pairCookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("device cookie SameSite = %v, want SameSiteStrictMode", pairCookie.SameSite)
	}
	wantMaxAge := int(auth.DeviceCookieTTL.Seconds())
	if pairCookie.MaxAge != wantMaxAge {
		t.Fatalf("device cookie MaxAge = %d, want %d (30 days)", pairCookie.MaxAge, wantMaxAge)
	}

	var respBody struct {
		DeviceID      string `json:"device_id"`
		TailscaleUser string `json:"tailscale_user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respBody); err != nil {
		t.Fatalf("decode pair response JSON: %v", err)
	}
	if respBody.DeviceID == "" {
		t.Fatal("pair response missing device_id")
	}
	if respBody.TailscaleUser != "alice@example.com" {
		t.Fatalf("pair response tailscale_user = %q, want %q", respBody.TailscaleUser, "alice@example.com")
	}

	// Reusing the burned token must fail with 401.
	reuseRec := httptest.NewRecorder()
	svc.HandlePair(reuseRec, newPairRequest(t, token, "Attacker Phone", "alice@example.com"))
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("reused token status = %d, want %d", reuseRec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(reuseRec.Body.String(), "already used") {
		t.Fatalf("reused token body = %q", reuseRec.Body.String())
	}
}

func TestPairingService_RejectsExpiredToken(t *testing.T) {
	st := openTestStore(t)
	past := time.Now().UTC().Add(-6 * time.Minute)
	current := past

	svc, err := auth.NewPairingService(auth.PairingConfig{
		Store: st,
		Now:   func() time.Time { return current },
	})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	token, _, err := svc.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	current = time.Now().UTC()

	rec := httptest.NewRecorder()
	svc.HandlePair(rec, newPairRequest(t, token, "Late Phone", "alice@example.com"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired token status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), "5 minutes") {
		t.Fatalf("expired token body = %q", rec.Body.String())
	}
}

func TestPairingService_RejectsInvalidAndEmptyToken(t *testing.T) {
	st := openTestStore(t)
	svc, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	for _, tc := range []struct {
		name string
		code string
	}{
		{name: "empty_token", code: ""},
		{name: "unknown_token", code: "not-a-real-pairing-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			svc.HandlePair(rec, newPairRequest(t, tc.code, "Phone", "alice@example.com"))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestPairingService_RateLimitsPairEndpoint(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().UTC()

	svc, err := auth.NewPairingService(auth.PairingConfig{
		Store: st,
		Now:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	for i := 1; i <= auth.DefaultPairRateLimit; i++ {
		rec := httptest.NewRecorder()
		svc.HandlePair(rec, newPairRequest(t, "wrong-token", "Phone", "alice@example.com"))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want %d (before rate limit triggers)", i, rec.Code, http.StatusUnauthorized)
		}
	}

	rec := httptest.NewRecorder()
	svc.HandlePair(rec, newPairRequest(t, "wrong-token", "Phone", "alice@example.com"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt within 1 minute: status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}

func TestPairingService_DeviceCookieMiddleware(t *testing.T) {
	st := openTestStore(t)
	svc, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	protected := func(nextCalled *bool, gotDevice *store.Device) http.Handler {
		return svc.RequireDeviceCookie(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*nextCalled = true
			if d, ok := auth.DeviceFromContext(r.Context()); ok {
				*gotDevice = d
			}
			w.WriteHeader(http.StatusOK)
		}))
	}

	t.Run("missing_cookie", func(t *testing.T) {
		var nextCalled bool
		var gotDevice store.Device
		req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
		rec := httptest.NewRecorder()

		protected(&nextCalled, &gotDevice).ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
		if nextCalled {
			t.Fatal("next handler was invoked without device cookie")
		}
	})

	t.Run("unknown_cookie", func(t *testing.T) {
		var nextCalled bool
		var gotDevice store.Device
		req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
		req.AddCookie(&http.Cookie{Name: auth.DeviceCookieName, Value: "unknown-cookie-secret"})
		rec := httptest.NewRecorder()

		protected(&nextCalled, &gotDevice).ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
		if nextCalled {
			t.Fatal("next handler was invoked for unknown device cookie")
		}
	})

	t.Run("expired_device_cookie", func(t *testing.T) {
		const rawExpiredCookie = "expired-device-cookie-value"
		err := st.CreateDevice(context.Background(), store.Device{
			ID:            "dev-expired",
			Name:          "Old Phone",
			TailscaleUser: "alice@example.com",
			CookieHash:    sha256Hex(rawExpiredCookie),
			ExpiresAt:     time.Now().UTC().Add(-1 * time.Minute).Unix(),
		})
		if err != nil {
			t.Fatalf("seed expired device: %v", err)
		}

		var nextCalled bool
		var gotDevice store.Device
		req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
		req.AddCookie(&http.Cookie{Name: auth.DeviceCookieName, Value: rawExpiredCookie})
		rec := httptest.NewRecorder()

		protected(&nextCalled, &gotDevice).ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
		if nextCalled {
			t.Fatal("next handler was invoked for expired device cookie")
		}
	})

	t.Run("valid_and_then_revoked_device_cookie", func(t *testing.T) {
		const rawValidCookie = "valid-device-cookie-value"
		err := st.CreateDevice(context.Background(), store.Device{
			ID:            "dev-active",
			Name:          "Active Phone",
			TailscaleUser: "alice@example.com",
			CookieHash:    sha256Hex(rawValidCookie),
			ExpiresAt:     time.Now().UTC().Add(auth.DeviceCookieTTL).Unix(),
		})
		if err != nil {
			t.Fatalf("seed active device: %v", err)
		}

		var nextCalled bool
		var gotDevice store.Device
		req := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
		req.AddCookie(&http.Cookie{Name: auth.DeviceCookieName, Value: rawValidCookie})
		rec := httptest.NewRecorder()

		protected(&nextCalled, &gotDevice).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("valid cookie status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !nextCalled {
			t.Fatal("next handler was not invoked for valid device cookie")
		}
		if gotDevice.ID != "dev-active" {
			t.Fatalf("DeviceFromContext ID = %q, want %q", gotDevice.ID, "dev-active")
		}

		// Revoke device and verify immediate 401.
		if err := st.RevokeDevice(context.Background(), "dev-active"); err != nil {
			t.Fatalf("RevokeDevice: %v", err)
		}

		nextCalled = false
		gotDevice = store.Device{}
		revokedReq := httptest.NewRequest(http.MethodGet, "https://roam.ts.net/api/v1/me", nil)
		revokedReq.AddCookie(&http.Cookie{Name: auth.DeviceCookieName, Value: rawValidCookie})
		revokedRec := httptest.NewRecorder()

		protected(&nextCalled, &gotDevice).ServeHTTP(revokedRec, revokedReq)

		if revokedRec.Code != http.StatusUnauthorized {
			t.Fatalf("revoked cookie status = %d, want %d", revokedRec.Code, http.StatusUnauthorized)
		}
		if nextCalled {
			t.Fatal("next handler was invoked for revoked device cookie")
		}
	})
}

func TestOriginMiddleware_RejectsCrossOriginAndMissingOrigin(t *testing.T) {
	const allowedHost = "roam.ts.net"

	tests := []struct {
		name      string
		method    string
		origin    string
		wsUpgrade bool
	}{
		{
			name:   "cross_origin_POST",
			method: http.MethodPost,
			origin: "https://evil.example.com",
		},
		{
			name:   "cross_origin_PATCH",
			method: http.MethodPatch,
			origin: "https://evil.example.com",
		},
		{
			name:   "cross_origin_DELETE",
			method: http.MethodDelete,
			origin: "https://evil.example.com",
		},
		{
			name:      "cross_origin_websocket_upgrade",
			method:    http.MethodGet,
			origin:    "https://evil.example.com",
			wsUpgrade: true,
		},
		{
			name:   "missing_origin_POST",
			method: http.MethodPost,
			origin: "",
		},
		{
			name:      "missing_origin_websocket_upgrade",
			method:    http.MethodGet,
			origin:    "",
			wsUpgrade: true,
		},
		{
			name:   "spoofed_suffix_origin",
			method: http.MethodPost,
			origin: "https://roam.ts.net.evil.com",
		},
		{
			name:   "spoofed_prefix_origin",
			method: http.MethodPost,
			origin: "https://evil.roam.ts.net",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			handler := auth.OriginMiddleware(allowedHost)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			}))

			target := "https://roam.ts.net/api/v1/sessions"
			if tc.wsUpgrade {
				target = "https://roam.ts.net/ws?session_id=s1"
			}
			req := httptest.NewRequest(tc.method, target, nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.wsUpgrade {
				req.Header.Set("Connection", "Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}
			if nextCalled {
				t.Fatal("next handler was invoked for rejected Origin")
			}
		})
	}
}

func TestOriginMiddleware_AllowsValidOriginAndSafeGET(t *testing.T) {
	const allowedHost = "roam.ts.net"

	tests := []struct {
		name      string
		method    string
		origin    string
		wsUpgrade bool
	}{
		{
			name:   "exact_match_POST",
			method: http.MethodPost,
			origin: "https://roam.ts.net",
		},
		{
			name:   "exact_match_PATCH",
			method: http.MethodPatch,
			origin: "https://roam.ts.net",
		},
		{
			name:   "exact_match_DELETE",
			method: http.MethodDelete,
			origin: "https://roam.ts.net",
		},
		{
			name:      "exact_match_websocket_upgrade",
			method:    http.MethodGet,
			origin:    "https://roam.ts.net",
			wsUpgrade: true,
		},
		{
			name:   "safe_GET_without_origin",
			method: http.MethodGet,
			origin: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			handler := auth.OriginMiddleware(allowedHost)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			}))

			target := "https://roam.ts.net/api/v1/sessions"
			if tc.wsUpgrade {
				target = "https://roam.ts.net/ws?session_id=s1"
			}
			req := httptest.NewRequest(tc.method, target, nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.wsUpgrade {
				req.Header.Set("Connection", "Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if !nextCalled {
				t.Fatal("next handler was not invoked for allowed request")
			}
		})
	}
}
