package main

import (
	"context"
	"fmt"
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
	"rsc.io/qr"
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
	isolateUpEnv(t)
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

	out, err := rc.waitUntil(deadline, lanPairOutputReady)
	phone := phoneURLPattern.FindStringSubmatch(out)
	if phone == nil || !laptopPortPattern.MatchString(out) {
		failMissingPhoneQR(t, rc.output(), err)
	}
	if strings.Contains(out, phone[1]+"/pair?code=") {
		t.Fatalf("startup text has %s/pair?code=, want %s/pair/<token>\n%s", phone[1], phone[1], out)
	}

	laptopPort := laptopPortPattern.FindStringSubmatch(out)
	if laptopPort == nil || phone == nil {
		t.Fatalf("startup text missing Laptop: http://127.0.0.1:<port> and Phone: http://<lan-ip>:<port>\n%s", out)
	}
	phoneURL, gotIP, gotPort := phone[1], phone[2], phone[3]
	if gotIP != phoneIP || gotPort != laptopPort[1] {
		t.Fatalf("Phone URL = %s, want http://%s:%s\n%s", phoneURL, phoneIP, laptopPort[1], out)
	}
	laptopURL := "http://127.0.0.1:" + laptopPort[1]
	if phoneURL == laptopURL || gotIP == "127.0.0.1" {
		t.Fatalf("Phone URL = %s, want the LAN address, not the laptop URL", phoneURL)
	}
	code := pairingCode(out, phoneURL)
	if code == "" {
		if err != nil {
			failMissingPhoneQR(t, rc.output(), err)
		}
		t.Fatalf("startup text missing %s/pair/<token>\n%s", phoneURL, out)
	}
	if err != nil {
		t.Fatalf("roam up --lan --bind-lan printed %s/pair/%s but exited before the phone URL stayed reachable: %v\n%s", phoneURL, code, err, out)
	}
	pairURL := phoneURL + "/pair/" + code
	phoneArt, artErr := renderedQR(pairURL)
	if artErr != nil {
		t.Fatalf("phone QR: %v", artErr)
	}
	if !strings.Contains(out, phoneArt) {
		t.Fatalf("process did not print a QR whose payload is the pairing URL %s\n%s", pairURL, out)
	}
	if bareArt, bareErr := renderedQR(phoneURL); bareErr == nil && strings.Contains(out, bareArt) && bareArt != phoneArt {
		t.Fatalf("QR payload is the bare phone URL %s, want %s", phoneURL, pairURL)
	}
	if laptopArt, laptopErr := renderedQR(laptopURL); laptopErr == nil && laptopArt == phoneArt {
		t.Fatalf("QR payload %s is the laptop URL, want the pairing URL", pairURL)
	}

	// Loopback-only listeners never accept a connection to the phone host.
	phoneHost := net.JoinHostPort(gotIP, gotPort)
	if err := waitHealth(deadline, rc, "http://"+phoneHost); err != nil {
		t.Fatalf("GET /healthz on announced phone host %s failed; a loopback-only bind must not pass: %v\n%s", phoneHost, err, rc.output())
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

func failMissingPhoneQR(t *testing.T, out string, err error) {
	t.Helper()
	laptop := laptopPortPattern.FindStringSubmatch(out)
	phone := phoneURLPattern.FindStringSubmatch(out)
	if laptop != nil && phone != nil {
		laptopURL := "http://127.0.0.1:" + laptop[1]
		phoneArt, phoneErr := renderedQR(phone[1])
		laptopArt, laptopErr := renderedQR(laptopURL)
		phonePrinted := phoneErr == nil && strings.Contains(out, phoneArt)
		laptopPrinted := laptopErr == nil && strings.Contains(out, laptopArt)
		if laptopPrinted && !phonePrinted {
			t.Fatalf("QR payload is the laptop URL %s, want the phone URL %s: %v\n%s", laptopURL, phone[1], err, out)
		}
		if phonePrinted {
			t.Fatalf("roam up --lan --bind-lan printed a QR for %s but exited before the phone URL stayed reachable: %v\n%s", phone[1], err, out)
		}
		t.Fatalf("process did not print a QR whose payload is the phone URL %s: %v\n%s", phone[1], err, out)
	}
	t.Fatalf("roam up --lan --bind-lan did not stay up and print laptop and phone URLs with a QR for the phone URL: %v\n%s", err, out)
}

func renderedQR(payload string) (string, error) {
	var buf strings.Builder
	if err := renderPairingQR(&buf, payload); err != nil {
		return "", err
	}
	art := buf.String()
	if err := qrArtEncodes(art, payload); err != nil {
		return "", err
	}
	return art, nil
}

func lanPairOutputReady(s string) bool {
	phone := phoneURLPattern.FindStringSubmatch(s)
	if phone == nil || !laptopPortPattern.MatchString(s) {
		return false
	}
	if pairingCode(s, phone[1]) != "" {
		return true
	}
	return strings.Contains(s, phone[1]+"/pair?code=")
}

func qrArtEncodes(art, payload string) error {
	code, err := qr.Encode(payload, qr.M)
	if err != nil {
		return err
	}
	const quiet = 4
	side := code.Size + quiet*2
	lines := strings.Split(strings.TrimSuffix(art, "\n"), "\n")
	if len(lines) == 0 {
		return fmt.Errorf("qr for %s has no rows", payload)
	}
	for y, line := range lines {
		columns := len([]rune(line))
		if columns > 80 {
			return fmt.Errorf("qr row %d columns = %d, want at most 80", y, columns)
		}
	}
	wantRows := (side + 1) / 2
	if len(lines) != wantRows {
		return fmt.Errorf("qr rows = %d, want %d for %s", len(lines), wantRows, payload)
	}
	sawModule := false
	for y, line := range lines {
		runes := []rune(line)
		if len(runes) != side {
			return fmt.Errorf("qr row %d columns = %d, want %d", y, len(runes), side)
		}
		topY := y * 2
		botY := topY + 1
		for x, glyph := range runes {
			top := code.Black(x-quiet, topY-quiet)
			bottom := botY < side && code.Black(x-quiet, botY-quiet)
			if top || bottom {
				sawModule = true
			}
			want := halfBlockGlyph(top, bottom)
			if glyph != want {
				return fmt.Errorf("qr module %d,%d = %q, want %q", x, y, string(glyph), string(want))
			}
		}
	}
	if !sawModule {
		return fmt.Errorf("qr for %s has no modules", payload)
	}
	return nil
}

func halfBlockGlyph(top, bottom bool) rune {
	switch {
	case top && bottom:
		return '█'
	case top:
		return '▀'
	case bottom:
		return '▄'
	default:
		return ' '
	}
}

var (
	laptopPortPattern = regexp.MustCompile(`Laptop:\s+http://127\.0\.0\.1:(\d+)(?:\s|$)`)
	phoneURLPattern   = regexp.MustCompile(`Phone:\s+(http://(\d+\.\d+\.\d+\.\d+):(\d+)(?:/[^\s]*)?)(?:\s|$)`)
)
