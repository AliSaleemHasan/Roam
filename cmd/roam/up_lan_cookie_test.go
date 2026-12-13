package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
)

func TestUpLANPairsOverHTTPWithCookieJar(t *testing.T) {
	isolateUpEnv(t)
	cfgDir := t.TempDir()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	rc := startRun(runCtx, "up", "--lan", "--config-dir", cfgDir, "--owner", testOwnerLogin)
	t.Cleanup(func() {
		stop()
		select {
		case <-rc.done:
		case <-time.After(2 * time.Second):
		}
	})

	out, err := rc.waitUntil(deadline, func(s string) bool {
		return absolutePairURL(s) != ""
	})
	pairURL := absolutePairURL(out)
	if pairURL == "" || err != nil {
		t.Fatalf("roam up --lan did not print pairing URL: %v\n%s", err, out)
	}

	pairSlash := strings.Index(pairURL, "/pair/")
	if pairSlash <= 0 {
		t.Fatalf("pair URL %q missing /pair/<token>", pairURL)
	}
	base := pairURL[:pairSlash]
	token := pairURL[pairSlash+len("/pair/"):]
	if token == "" {
		t.Fatalf("pair URL %q missing token", pairURL)
	}

	if err := waitHealth(deadline, rc, base); err != nil {
		t.Fatalf("roam up --lan did not become healthy at %s: %v\n%s", base, err, rc.output())
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 2 * time.Second}

	payload, err := json.Marshal(map[string]string{
		"code":        token,
		"device_name": "LAN Browser",
	})
	if err != nil {
		t.Fatalf("marshal pair request: %v", err)
	}
	pairReq, err := http.NewRequestWithContext(deadline, http.MethodPost, base+"/api/v1/pair", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("new pair request: %v", err)
	}
	pairReq.Header.Set("Content-Type", "application/json")
	pairReq.Header.Set("Origin", base)

	pairResp, err := client.Do(pairReq)
	if err != nil {
		t.Fatalf("POST /api/v1/pair: %v", err)
	}
	defer pairResp.Body.Close()

	if pairResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want %d", pairResp.StatusCode, http.StatusOK)
	}

	var deviceCookie *http.Cookie
	for _, c := range pairResp.Cookies() {
		if c.Name == auth.DeviceCookieName {
			deviceCookie = c
			break
		}
	}
	if deviceCookie == nil {
		t.Fatalf("POST /api/v1/pair missing %q cookie", auth.DeviceCookieName)
	}
	if deviceCookie.Secure {
		t.Fatalf("--lan HTTP POST /api/v1/pair emitted Secure cookie; browsers drop Secure cookies over plain HTTP (Set-Cookie: %q)", pairResp.Header.Get("Set-Cookie"))
	}
	if !deviceCookie.HttpOnly {
		t.Fatal("--lan device cookie must remain HttpOnly")
	}
	if deviceCookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("--lan device cookie SameSite = %v, want SameSiteStrictMode", deviceCookie.SameSite)
	}

	meReq, err := http.NewRequestWithContext(deadline, http.MethodGet, base+"/api/v1/me", nil)
	if err != nil {
		t.Fatalf("new /api/v1/me request: %v", err)
	}
	meResp, err := client.Do(meReq)
	if err != nil {
		t.Fatalf("GET /api/v1/me: %v", err)
	}
	defer meResp.Body.Close()

	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/me after --lan HTTP pair status = %d, want %d", meResp.StatusCode, http.StatusOK)
	}
}
