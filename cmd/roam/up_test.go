package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
)

const testOwnerLogin = "owner@example.com"

func TestUpLANPrintsPairURLAndReturnsOnCancel(t *testing.T) {
	isolateUpEnv(t)
	cfgDir := t.TempDir()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 2*time.Second)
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
		return absolutePairURL(s) != "" || strings.Contains(s, "/pair?code=")
	})
	if strings.Contains(out, "/pair?code=") {
		t.Fatalf("roam up --lan printed /pair?code=; want {base}/pair/<token>\n%s", out)
	}
	pairURL := absolutePairURL(out)
	if pairURL == "" {
		t.Fatalf("roam up --lan did not print an absolute URL containing /pair/<token>: %v\n%s", err, out)
	}
	if err != nil {
		t.Fatalf("roam up --lan printed %s but exited before staying ready: %v\n%s", pairURL, err, out)
	}

	pairSlash := strings.Index(pairURL, "/pair/")
	if pairSlash <= 0 {
		t.Fatalf("pair URL %s does not contain /pair/<token>", pairURL)
	}
	base := pairURL[:pairSlash]
	art, artErr := renderedQR(pairURL)
	if artErr != nil {
		t.Fatalf("pair QR: %v", artErr)
	}
	if !strings.Contains(out, art) {
		t.Fatalf("process did not print a QR whose payload is %s\n%s", pairURL, out)
	}
	if bareArt, bareErr := renderedQR(base); bareErr == nil && strings.Contains(out, bareArt) && bareArt != art {
		t.Fatalf("QR payload is the bare URL %s, want %s", base, pairURL)
	}
	if err := waitHealth(deadline, rc, base); err != nil {
		t.Fatalf("roam up --lan printed %s but did not become ready: %v", pairURL, err)
	}

	stop()
	code, err := rc.waitExit(deadline)
	if err != nil {
		t.Fatal("roam up --lan did not return after cancel before the 2s deadline")
	}
	if code != 0 {
		t.Fatalf("roam up --lan exit after cancel = %d, want 0\n%s", code, rc.output())
	}
}

func TestDevicesListAndRevokeInvalidatesCookie(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	ctx := context.Background()

	st, err := store.Open(ctx, filepath.Join(cfgDir, "roam.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing service: %v", err)
	}
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             fixedWhoIs{login: testOwnerLogin},
		OwnerLogin:        testOwnerLogin,
		Pairing:           pairing,
		AllowedOriginHost: "roam.example",
	})
	if err != nil {
		t.Fatalf("router: %v", err)
	}

	deviceID, cookie := pairThrough(t, router, pairing)
	if got := authedStatus(router, cookie); got != http.StatusOK {
		t.Fatalf("GET /api/v1/me before revoke = %d, want 200", got)
	}

	listCode, listOut, listErr := runCmd(ctx, "devices", "--config-dir", cfgDir, "list")
	if listCode != 0 || !strings.Contains(listOut, deviceID) {
		t.Errorf("roam devices list exit = %d, stdout = %q, stderr = %q; want paired device %s", listCode, listOut, listErr, deviceID)
	}

	revCode, _, revErr := runCmd(ctx, "devices", "--config-dir", cfgDir, "revoke", deviceID)
	if revCode != 0 {
		t.Errorf("roam devices revoke %s exit = %d, stderr = %q, want 0", deviceID, revCode, revErr)
	}
	if got := authedStatus(router, cookie); got != http.StatusUnauthorized {
		t.Fatalf("authenticated request after roam devices revoke returned %d, want 401; cookie was not invalidated", got)
	}
}

func TestNoPairOmitsQRAndRejectsPair(t *testing.T) {
	isolateUpEnv(t)
	cfgDir := t.TempDir()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	rc := startRun(runCtx, "up", "--lan", "--no-pair", "--config-dir", cfgDir, "--owner", testOwnerLogin)
	t.Cleanup(func() {
		stop()
		select {
		case <-rc.done:
		case <-time.After(2 * time.Second):
		}
	})

	out, err := rc.waitUntil(deadline, func(s string) bool {
		return absolutePairURL(s) != "" || strings.Contains(s, "/pair?code=") || listenBase(s) != ""
	})
	if absolutePairURL(out) != "" || strings.Contains(out, "/pair?code=") {
		t.Fatalf("roam up --lan --no-pair printed a pairing URL:\n%s", out)
	}
	base := listenBase(out)
	if base == "" || err != nil {
		t.Fatalf("roam up --lan --no-pair did not stay up so POST /api/v1/pair could be rejected: %v\n%s", err, out)
	}
	if err := waitHealth(deadline, rc, base); err != nil {
		t.Fatalf("roam up --lan --no-pair listen URL %s was not ready: %v", base, err)
	}

	meStatus, meErr := httpStatus(deadline, http.MethodGet, strings.TrimRight(base, "/")+"/api/v1/me", "")
	if meErr != nil {
		t.Fatalf("GET /api/v1/me: %v", meErr)
	}
	if meStatus != http.StatusUnauthorized {
		t.Fatalf("GET /api/v1/me without a cookie = %d, want 401 (WhoIs must allow --owner so a missing cookie is unauthorized)", meStatus)
	}

	dbPath := filepath.Join(cfgDir, "roam.db")
	if _, statErr := os.Stat(dbPath); statErr != nil {
		t.Fatalf("roam up did not create %s: %v", dbPath, statErr)
	}
	token := mintPairingToken(t, deadline, dbPath)
	body := fmt.Sprintf(`{"code":%q,"device_name":"phone"}`, token)
	status, postErr := httpStatus(deadline, http.MethodPost, strings.TrimRight(base, "/")+"/api/v1/pair", body)
	if postErr != nil {
		t.Fatalf("POST /api/v1/pair: %v", postErr)
	}
	if status < 400 {
		t.Fatalf("POST /api/v1/pair status = %d, want a rejection while --no-pair is set", status)
	}

	stop()
	code, waitErr := rc.waitExit(deadline)
	if waitErr != nil {
		t.Fatal("roam up --lan --no-pair did not return after cancel before the 2s deadline")
	}
	if code != 0 {
		t.Fatalf("roam up --lan --no-pair exit after cancel = %d, want 0\n%s", code, rc.output())
	}
}

func TestProviderAddWritesYAMLAfterConnectivityCheck(t *testing.T) {
	isolateHome(t)
	modelID := fmt.Sprintf("probe-%d", time.Now().UnixNano())

	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "refused", http.StatusServiceUnavailable)
	}))
	defer refused.Close()

	refusedDir := t.TempDir()
	code, _, stderr := runCmd(context.Background(),
		"provider", "--config-dir", refusedDir, "add",
		"--id", "local",
		"--base-url", refused.URL+"/v1",
		"--api-key-env", "ROAM_TEST_API_KEY",
	)
	refusedPath := filepath.Join(refusedDir, "providers.yaml")
	if code == 0 || fileExists(refusedPath) {
		t.Fatalf("refused provider connectivity check exit = %d, providers.yaml exists = %v; want non-zero and no file\nstderr: %s", code, fileExists(refusedPath), stderr)
	}

	var hits atomic.Int32
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"id":%q}]}`, modelID)
	}))
	defer okSrv.Close()

	okDir := t.TempDir()
	base := okSrv.URL + "/v1"
	code, stdout, stderr := runCmd(context.Background(),
		"provider", "--config-dir", okDir, "add",
		"--id", "local",
		"--base-url", base,
		"--api-key-env", "ROAM_TEST_API_KEY",
	)
	okPath := filepath.Join(okDir, "providers.yaml")
	if code != 0 || !fileExists(okPath) {
		t.Fatalf("roam provider add exit = %d; providers.yaml missing after a successful connectivity check\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if hits.Load() == 0 {
		t.Fatal("roam provider add wrote providers.yaml without contacting the connectivity server")
	}

	bundle, err := config.LoadDir(okDir)
	if err != nil {
		t.Fatalf("load providers.yaml: %v", err)
	}
	if len(bundle.Providers) != 1 {
		t.Fatalf("providers = %#v, want one entry", bundle.Providers)
	}
	got := bundle.Providers[0]
	if got.ID != "local" {
		t.Fatalf("provider id = %q, want local", got.ID)
	}
	if strings.TrimRight(got.BaseURL, "/") != base {
		t.Fatalf("provider base_url = %q, want %q", got.BaseURL, base)
	}
	if got.APIKeyEnv != "ROAM_TEST_API_KEY" {
		t.Fatalf("provider api_key_env = %q, want ROAM_TEST_API_KEY", got.APIKeyEnv)
	}
	foundModel := false
	for _, model := range got.Models {
		if model == modelID {
			foundModel = true
			break
		}
	}
	if !foundModel {
		t.Fatalf("provider models = %#v, want %q from the connectivity response", got.Models, modelID)
	}
}

func TestAgentAddWritesYAMLAfterConnectivityCheck(t *testing.T) {
	isolateHome(t)

	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "refused", http.StatusServiceUnavailable)
	}))
	defer refused.Close()

	refusedDir := t.TempDir()
	code, _, stderr := runCmd(context.Background(),
		"agent", "--config-dir", refusedDir, "add",
		"--id", "helper",
		"--protocol", "pty",
		"--command", "/bin/true",
		"--probe-url", refused.URL,
	)
	refusedPath := filepath.Join(refusedDir, "agents.yaml")
	if code == 0 || fileExists(refusedPath) {
		t.Fatalf("refused agent connectivity check exit = %d, agents.yaml exists = %v; want non-zero and no file\nstderr: %s", code, fileExists(refusedPath), stderr)
	}

	var hits atomic.Int32
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer okSrv.Close()

	okDir := t.TempDir()
	code, stdout, stderr := runCmd(context.Background(),
		"agent", "--config-dir", okDir, "add",
		"--id", "helper",
		"--protocol", "pty",
		"--command", "/bin/true",
		"--probe-url", okSrv.URL,
	)
	okPath := filepath.Join(okDir, "agents.yaml")
	if code != 0 || !fileExists(okPath) {
		t.Fatalf("roam agent add exit = %d; agents.yaml missing after a successful connectivity check\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if hits.Load() == 0 {
		t.Fatal("roam agent add wrote agents.yaml without contacting the connectivity server")
	}

	bundle, err := config.LoadDir(okDir)
	if err != nil {
		t.Fatalf("load agents.yaml: %v", err)
	}
	if len(bundle.Agents) != 1 {
		t.Fatalf("agents = %#v, want one entry", bundle.Agents)
	}
	got := bundle.Agents[0]
	if got.ID != "helper" || got.Protocol != config.ProtocolPTY || got.Command != "/bin/true" {
		t.Fatalf("agent = %#v, want id helper protocol pty command /bin/true", got)
	}
}

func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func isolateUpEnv(t *testing.T) {
	t.Helper()
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())
	stubLocalDiscoveryHTTP(t, "", "")
}

type fixedWhoIs struct {
	login string
}

func (f fixedWhoIs) WhoIs(context.Context, string) (transport.WhoIsIdentity, error) {
	return transport.WhoIsIdentity{LoginName: f.login}, nil
}

func pairThrough(t *testing.T, router http.Handler, pairing *auth.PairingService) (string, *http.Cookie) {
	t.Helper()
	token, _, err := pairing.GenerateToken(context.Background())
	if err != nil {
		t.Fatalf("generate pairing token: %v", err)
	}
	body := fmt.Sprintf(`{"code":%q,"device_name":"pocket-phone"}`, token)
	req := httptest.NewRequest(http.MethodPost, "https://roam.example/api/v1/pair", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode pair response: %v", err)
	}
	if resp.DeviceID == "" {
		t.Fatal("pair response missing device_id")
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == auth.DeviceCookieName {
			return resp.DeviceID, cookie
		}
	}
	t.Fatalf("pair response missing %s cookie", auth.DeviceCookieName)
	return "", nil
}

func authedStatus(router http.Handler, cookie *http.Cookie) int {
	req := httptest.NewRequest(http.MethodGet, "https://roam.example/api/v1/me", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code
}

func mintPairingToken(t *testing.T, ctx context.Context, dbPath string) string {
	t.Helper()
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open %s: %v", dbPath, err)
	}
	defer st.Close()
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing service: %v", err)
	}
	token, _, err := pairing.GenerateToken(ctx)
	if err != nil {
		t.Fatalf("generate pairing token: %v", err)
	}
	return token
}

func httpStatus(ctx context.Context, method, url, body string) (int, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, err
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

type safeBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *safeBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type runningCmd struct {
	stdout safeBuf
	stderr safeBuf
	code   int
	done   chan struct{}
}

func startRun(ctx context.Context, args ...string) *runningCmd {
	rc := &runningCmd{done: make(chan struct{})}
	go func() {
		rc.code = run(ctx, args, &rc.stdout, &rc.stderr)
		close(rc.done)
	}()
	return rc
}

func (rc *runningCmd) output() string {
	return rc.stdout.String() + rc.stderr.String()
}

func (rc *runningCmd) result() (int, bool) {
	select {
	case <-rc.done:
		return rc.code, true
	default:
		return 0, false
	}
}

func (rc *runningCmd) waitUntil(ctx context.Context, ready func(string) bool) (string, error) {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		out := rc.output()
		if ready(out) {
			if code, exited := rc.result(); exited {
				return out, fmt.Errorf("exited %d", code)
			}
			return out, nil
		}
		if code, exited := rc.result(); exited {
			return rc.output(), fmt.Errorf("exited %d", code)
		}
		select {
		case <-ctx.Done():
			return rc.output(), fmt.Errorf("deadline exceeded: %w", ctx.Err())
		case <-rc.done:
			return rc.output(), fmt.Errorf("exited %d", rc.code)
		case <-ticker.C:
		}
	}
}

func (rc *runningCmd) waitExit(ctx context.Context) (int, error) {
	select {
	case <-rc.done:
		return rc.code, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func waitHealth(ctx context.Context, rc *runningCmd, base string) error {
	endpoint := strings.TrimRight(base, "/") + "/healthz"
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	client := &http.Client{}
	var last error
	for {
		if code, exited := rc.result(); exited {
			return fmt.Errorf("exited %d before /healthz responded: %v", code, last)
		}
		reqCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
		if err != nil {
			cancel()
			return err
		}
		resp, err := client.Do(req)
		cancel()
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			last = fmt.Errorf("status %d", resp.StatusCode)
		} else {
			last = err
		}
		if ctx.Err() != nil {
			return fmt.Errorf("GET %s: %v", endpoint, last)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("GET %s: %v", endpoint, last)
		case <-ticker.C:
		}
	}
}

var (
	absolutePairURLPattern = regexp.MustCompile(`https?://[^\s]+/pair/[A-Za-z0-9_-]+`)
	listenURLPattern       = regexp.MustCompile(`https?://[^\s/]+`)
	listenHostPattern      = regexp.MustCompile(`(?:127\.0\.0\.1|localhost|\[::1\]):\d+`)
)

func absolutePairURL(output string) string {
	return absolutePairURLPattern.FindString(output)
}

func listenBase(output string) string {
	if absolutePairURL(output) != "" || strings.Contains(output, "/pair?code=") {
		return ""
	}
	if match := listenURLPattern.FindString(output); match != "" {
		return strings.TrimRight(match, ".,);\"'")
	}
	if match := listenHostPattern.FindString(output); match != "" {
		return "http://" + match
	}
	return ""
}

func runCmd(ctx context.Context, args ...string) (int, string, string) {
	var stdout, stderr safeBuf
	code := run(ctx, args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
