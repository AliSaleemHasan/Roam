package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
)

func TestUpBindLANWithoutLANRejectsWildcardBind(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	if err != nil {
		t.Fatalf("split reserved port: %v", err)
	}
	if port, convErr := strconv.Atoi(portStr); convErr != nil || port <= 0 {
		t.Fatalf("reserved port %q", portStr)
	}
	target := net.JoinHostPort("127.0.0.1", portStr)

	var bound atomic.Bool
	stopProbe := make(chan struct{})
	probeDone := make(chan struct{})
	go func() {
		defer close(probeDone)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopProbe:
				return
			case <-ticker.C:
				conn, dialErr := net.DialTimeout("tcp", target, 20*time.Millisecond)
				if dialErr == nil {
					bound.Store(true)
					_ = conn.Close()
					return
				}
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	code, stdout, stderr := runCmd(ctx, "up", "--bind-lan", "--addr", "0.0.0.0:"+portStr, "--config-dir", cfgDir, "--owner", testOwnerLogin)
	close(stopProbe)
	<-probeDone

	out := stdout + stderr
	if code == 0 {
		t.Fatalf("roam up --bind-lan without --lan exit = 0, want a validation failure\n%s", out)
	}
	if !bindLANRequiresLAN(out) {
		t.Fatalf("roam up --bind-lan without --lan did not report that --bind-lan requires --lan:\n%s", out)
	}
	if bound.Load() {
		t.Fatalf("roam up --bind-lan without --lan accepted TCP on %s; default mode must not bind a wildcard", target)
	}
}

func TestUpLANBindLANPrintsLaptopAndPhoneURLs(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()

	ip, err := transport.DetectPrivateIPv4()
	if err != nil {
		t.Fatalf("DetectPrivateIPv4: %v", err)
	}
	ip = ip.To4()
	if !privateLANIPv4(ip) {
		t.Fatalf("DetectPrivateIPv4 = %v, want a non-loopback private IPv4", ip)
	}
	phoneIP := ip.String()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	rc := startRun(runCtx, "up", "--lan", "--bind-lan", "--config-dir", cfgDir, "--owner", testOwnerLogin)
	t.Cleanup(func() {
		stop()
		select {
		case <-rc.done:
		case <-time.After(2 * time.Second):
		}
	})

	out, err := rc.waitUntil(deadline, func(s string) bool {
		return strings.Contains(s, "Laptop:") && strings.Contains(s, "Phone:")
	})
	if err != nil {
		t.Fatalf("roam up --lan --bind-lan did not stay up and announce both URLs: %v\n%s", err, out)
	}

	laptopPort := laptopPortPattern.FindStringSubmatch(out)
	phone := phoneURLPattern.FindStringSubmatch(out)
	if laptopPort == nil || phone == nil {
		t.Fatalf("startup text missing Laptop: http://127.0.0.1:<port> and Phone: http://<lan-ip>:<port>\n%s", out)
	}
	if phone[1] != phoneIP || phone[2] != laptopPort[1] {
		t.Fatalf("Phone URL host:port = %s:%s, want %s:%s\n%s", phone[1], phone[2], phoneIP, laptopPort[1], out)
	}

	if err := waitHealth(deadline, rc, "http://127.0.0.1:"+laptopPort[1]); err != nil {
		t.Fatalf("laptop URL was not reachable: %v\n%s", err, rc.output())
	}
}

func TestAllowedOriginHostsAcceptLoopbackAndLAN(t *testing.T) {
	const (
		port    = "7420"
		lanIP   = "192.168.51.24"
		foreign = "198.51.100.8"
	)
	loopHost := "127.0.0.1:" + port
	lanHost := lanIP + ":" + port
	allowed := []string{loopHost, lanHost}

	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st})
	if err != nil {
		t.Fatalf("pairing: %v", err)
	}
	router, err := server.NewRouter(server.RouterConfig{
		Store:              st,
		WhoIs:              fixedWhoIs{login: testOwnerLogin},
		OwnerLogin:         testOwnerLogin,
		Pairing:            pairing,
		AllowedOriginHosts: allowed,
		MountAPI: func(r chi.Router) {
			r.Post("/probe", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
		},
	})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	_, cookie := pairThrough(t, router, pairing)

	origins := []struct {
		origin string
		want   int
	}{
		{origin: "http://" + loopHost, want: http.StatusNoContent},
		{origin: "http://" + lanHost, want: http.StatusNoContent},
		{origin: "http://" + foreign + ":" + port, want: http.StatusForbidden},
	}
	for _, tc := range origins {
		req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/probe", nil)
		req.Header.Set("Origin", tc.origin)
		req.RemoteAddr = "192.0.2.10:1234"
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("POST /api/v1/probe Origin %s status = %d, want %d (body: %s)", tc.origin, rec.Code, tc.want, rec.Body.String())
		}
	}

	hub := server.NewWSHub(server.WSHubConfig{
		Store:              st,
		WhoIs:              fixedWhoIs{login: testOwnerLogin},
		OwnerLogin:         testOwnerLogin,
		Pairing:            pairing,
		AllowedOriginHosts: allowed,
	})
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?session_id=lan-origin&after=0"
	header := http.Header{
		"Cookie": {cookie.Name + "=" + cookie.Value},
	}
	for _, origin := range []string{"http://" + loopHost, "http://" + lanHost} {
		header.Set("Origin", origin)
		conn, resp, dialErr := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{HTTPHeader: header})
		if dialErr != nil {
			status := 0
			if resp != nil {
				status = resp.StatusCode
			}
			t.Fatalf("WebSocket Origin %s status = %d, want upgrade: %v", origin, status, dialErr)
		}
		_ = conn.CloseNow()
	}
	header.Set("Origin", "http://"+foreign+":"+port)
	conn, resp, dialErr := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{HTTPHeader: header})
	if conn != nil {
		_ = conn.CloseNow()
	}
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	if dialErr == nil || status != http.StatusForbidden {
		t.Fatalf("WebSocket foreign Origin status = %d, err = %v, want 403", status, dialErr)
	}
}

func bindLANRequiresLAN(out string) bool {
	lower := strings.ToLower(out)
	if strings.Contains(lower, "flag provided but not defined") {
		return false
	}
	if !strings.Contains(lower, "bind-lan") || !strings.Contains(lower, "--lan") {
		return false
	}
	return strings.Contains(lower, "require") || strings.Contains(lower, "must")
}

func privateLANIPv4(ip net.IP) bool {
	if ip == nil || ip.To4() == nil {
		return false
	}
	return ip.IsPrivate() && !ip.IsLoopback() && !ip.IsUnspecified()
}

var (
	laptopPortPattern = regexp.MustCompile(`Laptop:\s+http://127\.0\.0\.1:(\d+)`)
	phoneURLPattern   = regexp.MustCompile(`Phone:\s+http://(\d+\.\d+\.\d+\.\d+):(\d+)`)
)
