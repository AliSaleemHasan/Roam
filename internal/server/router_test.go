package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/go-chi/chi/v5"
)

type stubWhoIsClient struct {
	identity transport.WhoIsIdentity
	err      error
}

func (s *stubWhoIsClient) WhoIs(_ context.Context, _ string) (transport.WhoIsIdentity, error) {
	if s.err != nil {
		return transport.WhoIsIdentity{}, s.err
	}
	return s.identity, nil
}

type testRouterFixture struct {
	store   *store.SQLiteStore
	pairing *auth.PairingService
	whois   *stubWhoIsClient
	router  chi.Router
	cookie  *http.Cookie
}

func newTestRouterFixture(t *testing.T, modifyCfg func(*server.RouterConfig)) *testRouterFixture {
	t.Helper()

	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	pairing, err := auth.NewPairingService(auth.PairingConfig{
		Store: st,
	})
	if err != nil {
		t.Fatalf("auth.NewPairingService failed: %v", err)
	}

	whois := &stubWhoIsClient{
		identity: transport.WhoIsIdentity{
			LoginName: "alice@example.com",
		},
	}

	cfg := server.RouterConfig{
		Store:             st,
		WhoIs:             whois,
		OwnerLogin:        "alice@example.com",
		Pairing:           pairing,
		AllowedOriginHost: "roam.tailnet.ts.net",
	}
	if modifyCfg != nil {
		modifyCfg(&cfg)
	}

	router, err := server.NewRouter(cfg)
	if err != nil {
		t.Fatalf("server.NewRouter failed: %v", err)
	}

	return &testRouterFixture{
		store:   st,
		pairing: pairing,
		whois:   whois,
		router:  router,
	}
}

func (f *testRouterFixture) pairDevice(t *testing.T) *http.Cookie {
	t.Helper()

	token, _, err := f.pairing.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	body := bytes.NewBufferString(`{"code":"` + token + `","device_name":"Test Phone"}`)
	req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/pair", body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://roam.tailnet.ts.net")

	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.DeviceCookieName {
			f.cookie = c
			return c
		}
	}
	t.Fatalf("POST /api/v1/pair did not set %q cookie", auth.DeviceCookieName)
	return nil
}

func assertProblemResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) server.Problem {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body.String())
	}

	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, server.ProblemContentType) {
		t.Fatalf("Content-Type = %q, want prefix %q (body: %s)", ct, server.ProblemContentType, rec.Body.String())
	}

	var p server.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("failed to decode problem JSON: %v (body: %s)", err, rec.Body.String())
	}

	if p.Status != wantStatus {
		t.Errorf("problem.status = %d, want %d", p.Status, wantStatus)
	}
	if strings.TrimSpace(p.Type) == "" {
		t.Errorf("problem.type must not be empty")
	}
	if strings.TrimSpace(p.Title) == "" {
		t.Errorf("problem.title must not be empty")
	}
	if strings.TrimSpace(p.Detail) == "" {
		t.Errorf("problem.detail must not be empty")
	}
	if strings.TrimSpace(p.Code) == "" {
		t.Errorf("problem.code must not be empty")
	}
	if strings.TrimSpace(p.RequestID) == "" {
		t.Errorf("problem.request_id must not be empty")
	}

	return p
}

func TestProblemJSONFormatting(t *testing.T) {
	t.Run("WriteProblem emits strict RFC 9457 document", func(t *testing.T) {
		rec := httptest.NewRecorder()
		server.WriteProblem(rec, http.StatusConflict, "WORKTREE_BUSY", "Conflict", "project writer lease held", "req-abc-123")

		p := assertProblemResponse(t, rec, http.StatusConflict)
		if p.Code != "WORKTREE_BUSY" {
			t.Errorf("problem.code = %q, want %q", p.Code, "WORKTREE_BUSY")
		}
		if p.Title != "Conflict" {
			t.Errorf("problem.title = %q, want %q", p.Title, "Conflict")
		}
		if p.Detail != "project writer lease held" {
			t.Errorf("problem.detail = %q, want %q", p.Detail, "project writer lease held")
		}
		if p.RequestID != "req-abc-123" {
			t.Errorf("problem.request_id = %q, want %q", p.RequestID, "req-abc-123")
		}
	})

	t.Run("router error paths return RFC 9457 problem+json", func(t *testing.T) {
		fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
			cfg.MountAPI = func(r chi.Router) {
				r.Get("/panic", func(w http.ResponseWriter, r *http.Request) {
					panic("boom")
				})
			}
		})
		cookie := fx.pairDevice(t)

		// 404 Not Found
		req404 := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/does-not-exist", nil)
		req404.AddCookie(cookie)
		rec404 := httptest.NewRecorder()
		fx.router.ServeHTTP(rec404, req404)
		assertProblemResponse(t, rec404, http.StatusNotFound)

		// 405 Method Not Allowed
		req405 := httptest.NewRequest(http.MethodDelete, "https://roam.tailnet.ts.net/api/v1/me", nil)
		req405.Header.Set("Origin", "https://roam.tailnet.ts.net")
		req405.AddCookie(cookie)
		rec405 := httptest.NewRecorder()
		fx.router.ServeHTTP(rec405, req405)
		assertProblemResponse(t, rec405, http.StatusMethodNotAllowed)

		// 500 Recoverer catches panic
		req500 := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/panic", nil)
		req500.AddCookie(cookie)
		rec500 := httptest.NewRecorder()
		fx.router.ServeHTTP(rec500, req500)
		assertProblemResponse(t, rec500, http.StatusInternalServerError)

		// 401 Missing cookie
		req401 := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/me", nil)
		rec401 := httptest.NewRecorder()
		fx.router.ServeHTTP(rec401, req401)
		assertProblemResponse(t, rec401, http.StatusUnauthorized)

		// 403 WhoIs rejection
		fx.whois.err = errors.New("not on tailnet")
		req403 := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/me", nil)
		req403.AddCookie(cookie)
		rec403 := httptest.NewRecorder()
		fx.router.ServeHTTP(rec403, req403)
		assertProblemResponse(t, rec403, http.StatusForbidden)
	})
}

func TestIdempotencyReplayOnMutatingPOST(t *testing.T) {
	var calls atomic.Int32

	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		cfg.MountAPI = func(r chi.Router) {
			r.Post("/items", func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"item_id":       "itm_1",
					"created_count": n,
				})
			})
		}
	})
	cookie := fx.pairDevice(t)

	doPost := func(idemKey string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/items", strings.NewReader(`{"name":"demo"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://roam.tailnet.ts.net")
		req.Header.Set(server.IdempotencyKeyHeader, idemKey)
		req.AddCookie(cookie)

		rec := httptest.NewRecorder()
		fx.router.ServeHTTP(rec, req)
		return rec
	}

	before := time.Now()
	first := doPost("idem-key-1")
	if first.Code != http.StatusCreated {
		t.Fatalf("first POST status = %d, want 201 (body: %s)", first.Code, first.Body.String())
	}

	replay := doPost("idem-key-1")
	if replay.Code != first.Code {
		t.Fatalf("replay POST status = %d, want %d", replay.Code, first.Code)
	}
	if replay.Body.String() != first.Body.String() {
		t.Fatalf("replay body = %q, want exact match %q", replay.Body.String(), first.Body.String())
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler executed %d times for replayed Idempotency-Key, want 1", got)
	}

	// Verify 24h TTL persisted in real SQLite store.
	stored, err := fx.store.GetIdempotencyKey(context.Background(), "idem-key-1")
	if err != nil {
		t.Fatalf("store.GetIdempotencyKey(idem-key-1) failed: %v", err)
	}
	wantMinExp := before.Add(23 * time.Hour).Unix()
	wantMaxExp := before.Add(25 * time.Hour).Unix()
	if stored.ExpiresAt < wantMinExp || stored.ExpiresAt > wantMaxExp {
		t.Errorf("stored ExpiresAt = %d, want within [%d, %d] (~24h TTL)", stored.ExpiresAt, wantMinExp, wantMaxExp)
	}

	// Distinct key executes handler normally.
	second := doPost("idem-key-2")
	if second.Code != http.StatusCreated {
		t.Fatalf("second POST status = %d, want 201", second.Code)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("handler executed %d times after distinct key, want 2", got)
	}
}

func TestOversizeBodiesFailFastWith413ProblemJSON(t *testing.T) {
	if server.DefaultMaxMultipartBodyBytes != 15<<20 {
		t.Fatalf("DefaultMaxMultipartBodyBytes = %d, want %d (15 MiB)", server.DefaultMaxMultipartBodyBytes, 15<<20)
	}
	if server.DefaultMaxJSONBodyBytes <= 0 {
		t.Fatalf("DefaultMaxJSONBodyBytes = %d, want > 0", server.DefaultMaxJSONBodyBytes)
	}

	const (
		testJSONCap      = 128
		testMultipartCap = 512
	)

	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		cfg.MaxJSONBodyBytes = testJSONCap
		cfg.MaxMultipartBodyBytes = testMultipartCap
		cfg.MountAPI = func(r chi.Router) {
			r.Post("/upload", func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.ReadAll(r.Body); err != nil {
					var maxErr *http.MaxBytesError
					if errors.As(err, &maxErr) {
						server.WriteProblem(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Payload Too Large", "request body exceeds limit", "req-fallback")
						return
					}
					server.WriteProblem(w, http.StatusBadRequest, "BAD_REQUEST", "Bad Request", err.Error(), "req-fallback")
					return
				}
				w.WriteHeader(http.StatusOK)
			})
		}
	})
	cookie := fx.pairDevice(t)

	// 1. Oversize JSON body -> 413 RFC 9457 problem+json
	bigJSON := `{"text":"` + strings.Repeat("a", testJSONCap+64) + `"}`
	reqJSON := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/upload", strings.NewReader(bigJSON))
	reqJSON.Header.Set("Content-Type", "application/json")
	reqJSON.Header.Set("Origin", "https://roam.tailnet.ts.net")
	reqJSON.AddCookie(cookie)
	recJSON := httptest.NewRecorder()
	fx.router.ServeHTTP(recJSON, reqJSON)
	assertProblemResponse(t, recJSON, http.StatusRequestEntityTooLarge)

	// 2. Oversize multipart body -> 413 RFC 9457 problem+json
	buildMultipart := func(payloadSize int) (*bytes.Buffer, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile("audio", "clip.webm")
		if err != nil {
			t.Fatalf("CreateFormFile failed: %v", err)
		}
		if _, err := part.Write(bytes.Repeat([]byte("x"), payloadSize)); err != nil {
			t.Fatalf("part.Write failed: %v", err)
		}
		if err := mw.Close(); err != nil {
			t.Fatalf("mw.Close failed: %v", err)
		}
		return &buf, mw.FormDataContentType()
	}

	bigMP, bigCT := buildMultipart(testMultipartCap + 128)
	reqBigMP := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/upload", bigMP)
	reqBigMP.Header.Set("Content-Type", bigCT)
	reqBigMP.Header.Set("Origin", "https://roam.tailnet.ts.net")
	reqBigMP.AddCookie(cookie)
	recBigMP := httptest.NewRecorder()
	fx.router.ServeHTTP(recBigMP, reqBigMP)
	assertProblemResponse(t, recBigMP, http.StatusRequestEntityTooLarge)

	// 3. Multipart body above JSON cap (128) but within multipart cap (512) -> 200 OK
	okMP, okCT := buildMultipart(200)
	reqOKMP := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/upload", okMP)
	reqOKMP.Header.Set("Content-Type", okCT)
	reqOKMP.Header.Set("Origin", "https://roam.tailnet.ts.net")
	reqOKMP.AddCookie(cookie)
	recOKMP := httptest.NewRecorder()
	fx.router.ServeHTTP(recOKMP, reqOKMP)
	if recOKMP.Code != http.StatusOK {
		t.Fatalf("in-limit multipart status = %d, want 200 (body: %s)", recOKMP.Code, recOKMP.Body.String())
	}
}

func TestAuthMiddlewareChainOrderHealthzAndMe(t *testing.T) {
	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		cfg.MountAPI = func(r chi.Router) {
			r.Post("/mutate", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
		}
	})

	// 1. GET /healthz succeeds without WhoIs or device cookie.
	fx.whois.err = errors.New("no tailscale identity on loopback health check")
	reqHealth := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/healthz", nil)
	recHealth := httptest.NewRecorder()
	fx.router.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200 (body: %s)", recHealth.Code, recHealth.Body.String())
	}

	// 2. WhoIs runs BEFORE Cookie on /api/v1/me: failing WhoIs + no cookie => 403 (not 401).
	reqWhoIsFirst := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/me", nil)
	recWhoIsFirst := httptest.NewRecorder()
	fx.router.ServeHTTP(recWhoIsFirst, reqWhoIsFirst)
	assertProblemResponse(t, recWhoIsFirst, http.StatusForbidden)

	// Restore valid WhoIs identity.
	fx.whois.err = nil

	// 3. Cookie runs AFTER WhoIs and BEFORE Origin on mutating POST:
	// valid WhoIs + missing cookie + missing Origin => 401 (not 403).
	reqCookieBeforeOrigin := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/mutate", nil)
	recCookieBeforeOrigin := httptest.NewRecorder()
	fx.router.ServeHTTP(recCookieBeforeOrigin, reqCookieBeforeOrigin)
	assertProblemResponse(t, recCookieBeforeOrigin, http.StatusUnauthorized)

	// 4. Pair device (requires WhoIs, does not require Cookie) and verify GET /api/v1/me.
	cookie := fx.pairDevice(t)
	reqMe := httptest.NewRequest(http.MethodGet, "https://roam.tailnet.ts.net/api/v1/me", nil)
	reqMe.AddCookie(cookie)
	recMe := httptest.NewRecorder()
	fx.router.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/me status = %d, want 200 (body: %s)", recMe.Code, recMe.Body.String())
	}
	var me server.MeResponse
	if err := json.Unmarshal(recMe.Body.Bytes(), &me); err != nil {
		t.Fatalf("decode GET /api/v1/me failed: %v", err)
	}
	if me.DeviceID == "" {
		t.Errorf("me.DeviceID is empty")
	}
	if me.TailscaleUser != "alice@example.com" {
		t.Errorf("me.TailscaleUser = %q, want %q", me.TailscaleUser, "alice@example.com")
	}
	if me.PairedAt <= 0 {
		t.Errorf("me.PairedAt = %d, want > 0", me.PairedAt)
	}

	// 5. Origin runs AFTER Cookie on mutating POST:
	// valid WhoIs + valid cookie + wrong Origin => 403.
	reqBadOrigin := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/mutate", nil)
	reqBadOrigin.Header.Set("Origin", "https://evil.example.com")
	reqBadOrigin.AddCookie(cookie)
	recBadOrigin := httptest.NewRecorder()
	fx.router.ServeHTTP(recBadOrigin, reqBadOrigin)
	assertProblemResponse(t, recBadOrigin, http.StatusForbidden)

	// 6. Valid WhoIs + valid cookie + matching Origin => 200 OK.
	reqGoodMutate := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/mutate", nil)
	reqGoodMutate.Header.Set("Origin", "https://roam.tailnet.ts.net")
	reqGoodMutate.AddCookie(cookie)
	recGoodMutate := httptest.NewRecorder()
	fx.router.ServeHTTP(recGoodMutate, reqGoodMutate)
	if recGoodMutate.Code != http.StatusOK {
		t.Fatalf("valid POST /api/v1/mutate status = %d, want 200 (body: %s)", recGoodMutate.Code, recGoodMutate.Body.String())
	}
}
