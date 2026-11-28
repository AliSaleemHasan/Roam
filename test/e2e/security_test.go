package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/coder/websocket"
)

func TestSecurityNegativeCases(t *testing.T) {
	root := moduleRoot()
	beforeCheckout := snapshotCheckout(t, root)
	t.Cleanup(func() {
		after := snapshotCheckout(t, root)
		if after != beforeCheckout {
			t.Errorf("launch checkout changed\nbefore:\n%s\nafter:\n%s", beforeCheckout, after)
		}
	})

	repo := t.TempDir()
	initFixtureRepo(t, repo)
	cfgDir := t.TempDir()
	writeDaemonConfig(t, cfgDir, repo, "http://127.0.0.1:1", []string{"--mode=acp"})

	d := startDaemon(t, cfgDir)
	defer d.Stop()
	pairFromQR(t, d)

	var failures []string
	record := func(name string, res apiResult) {
		if res.Status == 0 {
			failures = append(failures, name+": "+res.Body)
			return
		}
		d.note(res)
	}

	me := d.call(http.MethodGet, "/api/v1/me", nil, 5*time.Second)
	record("owner /me", me)
	if me.Status != http.StatusOK || !strings.Contains(me.Body, e2eOwner) {
		failures = append(failures, fmt.Sprintf("owner GET /me status = %d, want 200 for %s; body %s", me.Status, e2eOwner, clip(me.Body)))
	}

	// roam up --lan installs staticWhoIs, which ignores the peer address and always returns the owner.
	who := whoIsMismatch(t)
	record("whois", who.mismatch)
	record("whois owner", who.owner)
	if who.login != strangerLogin {
		failures = append(failures, fmt.Sprintf("WhoIs client the mismatch request hit returned %q, want %s", who.login, strangerLogin))
	}
	if msg := problemFailure(who.mismatch, http.StatusForbidden, "FORBIDDEN"); msg != "" {
		failures = append(failures, "WhoIs mismatch for "+who.login+": "+msg)
	}
	if msg := problemFailure(who.owner, http.StatusUnauthorized, "UNAUTHORIZED"); msg != "" {
		failures = append(failures, "WhoIs owner follow-up: "+msg)
	}

	burned := d.call(http.MethodPost, "/api/v1/pair", map[string]string{
		"code":        pairingCode(d),
		"device_name": "replay",
	}, 5*time.Second)
	record("burned", burned)
	if msg := problemFailure(burned, http.StatusUnauthorized, "UNAUTHORIZED"); msg != "" {
		failures = append(failures, "burned QR: "+msg)
	}

	attempts := 2
	for attempts < 5 {
		bad := d.call(http.MethodPost, "/api/v1/pair", map[string]string{
			"code":        fmt.Sprintf("not-a-code-%d", attempts),
			"device_name": "probe",
		}, 5*time.Second)
		record("pair probe", bad)
		attempts++
		if bad.Status == http.StatusTooManyRequests {
			failures = append(failures, fmt.Sprintf("/pair returned 429 on attempt %d, want the first five attempts accepted by the rate limiter", attempts))
			break
		}
		if msg := problemFailure(bad, http.StatusUnauthorized, "UNAUTHORIZED"); msg != "" {
			failures = append(failures, fmt.Sprintf("/pair attempt %d: %s", attempts, msg))
		}
	}
	limited := d.call(http.MethodPost, "/api/v1/pair", map[string]string{
		"code":        "not-a-code-limited",
		"device_name": "probe",
	}, 5*time.Second)
	record("limited", limited)
	if msg := problemFailure(limited, http.StatusTooManyRequests, "TOO_MANY_REQUESTS"); msg != "" {
		failures = append(failures, "/pair rate limit: "+msg)
	}

	cross := d.callAs(http.MethodPost, "/api/v1/projects", map[string]any{
		"name": "evil",
		"path": repo,
	}, 5*time.Second, "https://evil.example", d.cookie)
	record("cross-origin REST", cross)
	if msg := problemFailure(cross, http.StatusForbidden, "FORBIDDEN"); msg != "" {
		failures = append(failures, "cross-origin REST: "+msg)
	}

	wsStatus, wsCT, wsBody := crossOriginSocket(d)
	d.bodies.Write([]byte(wsBody))
	if wsStatus != http.StatusForbidden {
		failures = append(failures, fmt.Sprintf("cross-origin websocket status = %d, want 403; body %s", wsStatus, clip(wsBody)))
	} else if strings.HasPrefix(wsCT, "application/problem+json") {
		if msg := problemFailure(apiResult{Status: wsStatus, Header: http.Header{"Content-Type": []string{wsCT}}, Body: wsBody}, http.StatusForbidden, "FORBIDDEN"); msg != "" {
			failures = append(failures, "cross-origin websocket: "+msg)
		}
	}

	caps := d.call(http.MethodGet, "/api/v1/capabilities", nil, 5*time.Second)
	record("capabilities", caps)

	for _, secret := range []struct{ name, value string }{
		{"API key", e2eAPIKey},
		{"device cookie", cookieValue(d)},
	} {
		if secret.value == "" {
			continue
		}
		for _, blob := range []struct{ name, text string }{
			{"stdout", d.stdout.String()},
			{"stderr", d.stderr.String()},
			{"api bodies", d.bodies.String()},
		} {
			if strings.Contains(blob.text, secret.value) {
				failures = append(failures, blob.name+" contains the "+secret.name)
			}
		}
	}

	if len(failures) > 0 {
		t.Fatalf("security negative cases:\n%s\nstderr:\n%s", strings.Join(failures, "\n"), tail(d.stderr.String(), 2000))
	}
}

const strangerLogin = "stranger@example.com"

// scriptedWhoIs returns a non-owner login for the first call and the owner after that.
// staticWhoIs in roam up --lan cannot do this.
type scriptedWhoIs struct {
	owner string
	mu    sync.Mutex
	calls []string
}

func (s *scriptedWhoIs) WhoIs(context.Context, string) (transport.WhoIsIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	login := s.owner
	if len(s.calls) == 0 {
		login = strangerLogin
	}
	s.calls = append(s.calls, login)
	return transport.WhoIsIdentity{LoginName: login}, nil
}

func (s *scriptedWhoIs) loginAt(i int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= len(s.calls) {
		return ""
	}
	return s.calls[i]
}

type whoIsExchange struct {
	mismatch apiResult
	owner    apiResult
	login    string
}

func whoIsMismatch(t *testing.T) whoIsExchange {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir()+"/whois.db")
	if err != nil {
		t.Fatalf("open WhoIs store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing service: %v", err)
	}
	who := &scriptedWhoIs{owner: e2eOwner}
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             who,
		OwnerLogin:        e2eOwner,
		Pairing:           pairing,
		AllowedOriginHost: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("build router: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	mismatch := getAPI(t, srv.URL+"/api/v1/me")
	owner := getAPI(t, srv.URL+"/api/v1/me")
	return whoIsExchange{mismatch: mismatch, owner: owner, login: who.loginAt(0)}
}

func getAPI(t *testing.T, url string) apiResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return apiResult{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: string(raw)}
}

func (d *daemon) note(res apiResult) {
	if res.Body != "" {
		d.bodies.Write([]byte(res.Body))
	}
}

func problemFailure(res apiResult, wantStatus int, wantCode string) string {
	if res.Status != wantStatus {
		return fmt.Sprintf("status %d, want %d; body %s", res.Status, wantStatus, clip(res.Body))
	}
	ct := ""
	if res.Header != nil {
		ct = res.Header.Get("Content-Type")
	}
	if !strings.HasPrefix(ct, "application/problem+json") {
		return fmt.Sprintf("content-type %q, want application/problem+json; body %s", ct, clip(res.Body))
	}
	var problem struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal([]byte(res.Body), &problem); err != nil {
		return fmt.Sprintf("problem JSON: %v; body %s", err, clip(res.Body))
	}
	if problem.Type == "" || problem.Title == "" || problem.Status != wantStatus || problem.Code != wantCode {
		return fmt.Sprintf("problem = %+v, want status %d code %s", problem, wantStatus, wantCode)
	}
	return ""
}

func crossOriginSocket(d *daemon) (int, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	header := http.Header{}
	header.Set("Origin", "https://evil.example")
	if d.cookie != nil {
		header.Set("Cookie", d.cookie.Name+"="+d.cookie.Value)
	}
	conn, resp, err := websocket.Dial(ctx, strings.Replace(d.base, "http", "ws", 1)+"/ws?session_id=security&after=0", &websocket.DialOptions{
		HTTPHeader: header,
	})
	if conn != nil {
		conn.CloseNow()
	}
	if resp == nil {
		return 0, "", errString(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(raw)
}

func pairingCode(d *daemon) string {
	pairURL := pairURLPattern.FindString(d.stdout.String())
	const marker = "code="
	if i := strings.LastIndex(pairURL, marker); i >= 0 {
		return pairURL[i+len(marker):]
	}
	return ""
}

func cookieValue(d *daemon) string {
	if d.cookie == nil {
		return ""
	}
	return d.cookie.Value
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
