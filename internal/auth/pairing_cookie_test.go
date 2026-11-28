package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/auth"
)

func TestPairingService_CookieSecureFlag(t *testing.T) {
	tests := []struct {
		name           string
		insecureCookie bool
		wantSecure     bool
	}{
		{
			name:           "default_sets_secure_cookie",
			insecureCookie: false,
			wantSecure:     true,
		},
		{
			name:           "insecure_cookie_omits_secure",
			insecureCookie: true,
			wantSecure:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := openTestStore(t)
			cfg := auth.PairingConfig{Store: st}
			if tc.insecureCookie {
				cfg.InsecureCookie = true
			}

			svc, err := auth.NewPairingService(cfg)
			if err != nil {
				t.Fatalf("NewPairingService: %v", err)
			}

			token, _, err := svc.GenerateToken(context.Background())
			if err != nil {
				t.Fatalf("GenerateToken: %v", err)
			}

			rec := httptest.NewRecorder()
			svc.HandlePair(rec, newPairRequest(t, token, "Phone", "alice@example.com"))

			if rec.Code != http.StatusOK {
				t.Fatalf("POST /api/v1/pair status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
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
			if pairCookie.Secure != tc.wantSecure {
				t.Fatalf("device cookie Secure = %v, want %v (Set-Cookie: %q)", pairCookie.Secure, tc.wantSecure, rec.Header().Get("Set-Cookie"))
			}
			if !pairCookie.HttpOnly {
				t.Fatal("device cookie must be HttpOnly")
			}
			if pairCookie.SameSite != http.SameSiteStrictMode {
				t.Fatalf("device cookie SameSite = %v, want SameSiteStrictMode", pairCookie.SameSite)
			}
		})
	}
}

func TestPairingService_EmptyCodeErrorReferencesPairPath(t *testing.T) {
	st := openTestStore(t)
	svc, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}

	rec := httptest.NewRecorder()
	svc.HandlePair(rec, newPairRequest(t, "", "Phone", "alice@example.com"))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty code status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "/pair/") {
		t.Fatalf("empty code error body = %q, want it to reference /pair/", body)
	}
}
