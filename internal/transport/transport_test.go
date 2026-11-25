package transport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/logging"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
)

type mockWhoIsClient struct {
	identity transport.WhoIsIdentity
	err      error
	calls    int
	lastAddr string
}

func (m *mockWhoIsClient) WhoIs(_ context.Context, remoteAddr string) (transport.WhoIsIdentity, error) {
	m.calls++
	m.lastAddr = remoteAddr
	if m.err != nil {
		return transport.WhoIsIdentity{}, m.err
	}
	return m.identity, nil
}

func TestTSNetTransportConfigAndSecurityInvariants(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	defaultTr, err := transport.NewTSNetTransport(transport.TSNetConfig{})
	if err != nil {
		t.Fatalf("NewTSNetTransport(default) unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = defaultTr.Close() })

	wantDefaultDir := filepath.Join(fakeHome, ".roam", "tsnet")
	if got := defaultTr.StateDir(); got != wantDefaultDir {
		t.Fatalf("default StateDir() = %q, want %q", got, wantDefaultDir)
	}
	if got := defaultTr.ListenAddr(); got != ":443" {
		t.Fatalf("default ListenAddr() = %q, want %q", got, ":443")
	}
	if defaultTr.FunnelEnabled() {
		t.Fatalf("FunnelEnabled() = true, want false")
	}
	if defaultTr.DevMode() {
		t.Fatalf("DevMode() = true, want false")
	}

	// Verify public transport methods exist with expected signatures without dialing live Tailscale.
	var _ func(context.Context) (net.Listener, error) = defaultTr.ListenTLS
	var _ func(context.Context) (transport.WhoIsClient, error) = defaultTr.WhoIsClient

	customBase := t.TempDir()
	customTr, err := transport.NewTSNetTransport(transport.TSNetConfig{
		StateDir: customBase,
	})
	if err != nil {
		t.Fatalf("NewTSNetTransport(custom state dir) unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = customTr.Close() })

	wantCustomDir := filepath.Join(customBase, "tsnet")
	if got := customTr.StateDir(); got != wantCustomDir {
		t.Fatalf("custom StateDir() = %q, want %q", got, wantCustomDir)
	}

	if _, err := transport.NewTSNetTransport(transport.TSNetConfig{
		StateDir:     customBase,
		EnableFunnel: true,
	}); !errors.Is(err, transport.ErrFunnelDisabled) {
		t.Fatalf("EnableFunnel=true error = %v, want %v", err, transport.ErrFunnelDisabled)
	}

	for _, addr := range []string{"0.0.0.0:443", "0.0.0.0:8080", "[::]:443"} {
		if _, err := transport.NewTSNetTransport(transport.TSNetConfig{
			StateDir:   customBase,
			ListenAddr: addr,
		}); !errors.Is(err, transport.ErrWildcardBind) {
			t.Fatalf("ListenAddr=%q error = %v, want %v", addr, err, transport.ErrWildcardBind)
		}
	}
}

func TestOwnerBootstrapLocksAndEnforcesImmutability(t *testing.T) {
	ctx := context.Background()

	t.Run("whois locks first run and rejects subsequent mismatch", func(t *testing.T) {
		st, err := store.Open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		aliceWhoIs := &mockWhoIsClient{
			identity: transport.WhoIsIdentity{LoginName: "alice@example.com"},
		}
		owner, err := transport.BootstrapOwner(ctx, st, aliceWhoIs, transport.OwnerBootstrapOptions{
			RemoteAddr: "100.64.0.10:443",
		})
		if err != nil {
			t.Fatalf("first BootstrapOwner unexpected error: %v", err)
		}
		if owner != "alice@example.com" {
			t.Fatalf("first BootstrapOwner = %q, want %q", owner, "alice@example.com")
		}
		if aliceWhoIs.calls != 1 {
			t.Fatalf("WhoIs calls = %d, want 1", aliceWhoIs.calls)
		}

		persisted, err := st.GetOwner(ctx)
		if err != nil {
			t.Fatalf("GetOwner: %v", err)
		}
		if persisted != "alice@example.com" {
			t.Fatalf("daemon_meta owner_login = %q, want %q", persisted, "alice@example.com")
		}

		// Subsequent startup with the same owner succeeds.
		owner, err = transport.BootstrapOwner(ctx, st, aliceWhoIs, transport.OwnerBootstrapOptions{
			RemoteAddr: "100.64.0.10:443",
		})
		if err != nil {
			t.Fatalf("matching subsequent BootstrapOwner unexpected error: %v", err)
		}
		if owner != "alice@example.com" {
			t.Fatalf("matching subsequent BootstrapOwner = %q, want %q", owner, "alice@example.com")
		}

		// Subsequent startup with a different Tailnet identity is rejected and does not overwrite.
		malloryWhoIs := &mockWhoIsClient{
			identity: transport.WhoIsIdentity{LoginName: "mallory@example.com"},
		}
		if _, err := transport.BootstrapOwner(ctx, st, malloryWhoIs, transport.OwnerBootstrapOptions{
			RemoteAddr: "100.64.0.99:443",
		}); !errors.Is(err, transport.ErrOwnerMismatch) {
			t.Fatalf("mismatched WhoIs error = %v, want %v", err, transport.ErrOwnerMismatch)
		}

		// Subsequent startup with a conflicting --owner override is also rejected.
		if _, err := transport.BootstrapOwner(ctx, st, aliceWhoIs, transport.OwnerBootstrapOptions{
			OwnerOverride: "mallory@example.com",
		}); !errors.Is(err, transport.ErrOwnerMismatch) {
			t.Fatalf("mismatched OwnerOverride error = %v, want %v", err, transport.ErrOwnerMismatch)
		}

		persisted, err = st.GetOwner(ctx)
		if err != nil {
			t.Fatalf("GetOwner after rejected attempts: %v", err)
		}
		if persisted != "alice@example.com" {
			t.Fatalf("daemon_meta owner_login mutated to %q, want %q", persisted, "alice@example.com")
		}
	})

	t.Run("explicit owner override locks first run and enforces immutability", func(t *testing.T) {
		st, err := store.Open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		owner, err := transport.BootstrapOwner(ctx, st, nil, transport.OwnerBootstrapOptions{
			OwnerOverride: "owner@example.com",
		})
		if err != nil {
			t.Fatalf("BootstrapOwner(OwnerOverride) unexpected error: %v", err)
		}
		if owner != "owner@example.com" {
			t.Fatalf("BootstrapOwner(OwnerOverride) = %q, want %q", owner, "owner@example.com")
		}

		persisted, err := st.GetOwner(ctx)
		if err != nil {
			t.Fatalf("GetOwner: %v", err)
		}
		if persisted != "owner@example.com" {
			t.Fatalf("daemon_meta owner_login = %q, want %q", persisted, "owner@example.com")
		}

		if _, err := transport.BootstrapOwner(ctx, st, nil, transport.OwnerBootstrapOptions{
			OwnerOverride: "other@example.com",
		}); !errors.Is(err, transport.ErrOwnerMismatch) {
			t.Fatalf("conflicting OwnerOverride error = %v, want %v", err, transport.ErrOwnerMismatch)
		}

		persisted, err = st.GetOwner(ctx)
		if err != nil {
			t.Fatalf("GetOwner after conflict: %v", err)
		}
		if persisted != "owner@example.com" {
			t.Fatalf("daemon_meta owner_login mutated to %q, want %q", persisted, "owner@example.com")
		}
	})

	t.Run("rejects shared or tagged identity on first run", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			id   transport.WhoIsIdentity
		}{
			{name: "shared", id: transport.WhoIsIdentity{LoginName: "alice@example.com", IsShared: true}},
			{name: "tagged", id: transport.WhoIsIdentity{LoginName: "tag:dev", IsTagged: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				st, err := store.Open(ctx, ":memory:")
				if err != nil {
					t.Fatalf("store.Open: %v", err)
				}
				t.Cleanup(func() { _ = st.Close() })

				_, err = transport.BootstrapOwner(ctx, st, &mockWhoIsClient{identity: tc.id}, transport.OwnerBootstrapOptions{
					RemoteAddr: "100.64.0.20:443",
				})
				if err == nil {
					t.Fatalf("BootstrapOwner(%s) succeeded, want error", tc.name)
				}
				persisted, err := st.GetOwner(ctx)
				if err != nil {
					t.Fatalf("GetOwner: %v", err)
				}
				if persisted != "" {
					t.Fatalf("daemon_meta owner_login = %q, want empty after rejected bootstrap", persisted)
				}
			})
		}
	})
}

func TestLANTransportLifecycleAndWarning(t *testing.T) {
	ctx := context.Background()

	var logBuf bytes.Buffer
	logger := logging.NewLogger(&logBuf, slog.LevelInfo, nil)

	tr, err := transport.NewLANTransport(transport.LANConfig{
		Addr:   "127.0.0.1:0",
		Logger: logger,
	})
	if err != nil {
		t.Fatalf("NewLANTransport unexpected error: %v", err)
	}
	if !tr.DevMode() {
		t.Fatalf("DevMode() = false, want true")
	}

	ln, err := tr.Listen(ctx)
	if err != nil {
		t.Fatalf("Listen unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = tr.Close() })

	boundAddr := ln.Addr().String()
	host, portStr, err := net.SplitHostPort(boundAddr)
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", boundAddr, err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("bound host = %q, want 127.0.0.1", host)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("bound ephemeral port = %q, want > 0", portStr)
	}
	if tr.Addr() != boundAddr {
		t.Fatalf("tr.Addr() = %q, want %q", tr.Addr(), boundAddr)
	}

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("lan-ok"))
		}),
	}
	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- srv.Serve(ln)
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + boundAddr + "/healthz")
	if err != nil {
		t.Fatalf("HTTP GET over LAN listener failed: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read HTTP response body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "lan-ok" {
		t.Fatalf("HTTP response = %d %q, want 200 %q", resp.StatusCode, string(body), "lan-ok")
	}

	// Verify prominent startup security warning was logged at WARN level.
	var warnFound bool
	for _, line := range strings.Split(strings.TrimSpace(logBuf.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal log line %q: %v", line, err)
		}
		level, _ := rec["level"].(string)
		msg, _ := rec["msg"].(string)
		lower := strings.ToLower(msg + " " + line)
		if level == "WARN" && strings.Contains(lower, "lan") && (strings.Contains(lower, "dev") || strings.Contains(lower, "warning") || strings.Contains(lower, "security")) {
			warnFound = true
			break
		}
	}
	if !warnFound {
		t.Fatalf("expected WARN-level security warning for --lan startup in logs, got: %s", logBuf.String())
	}

	if err := tr.Close(); err != nil {
		t.Fatalf("Close() unexpected error: %v", err)
	}
	select {
	case <-serveErrCh:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP server did not exit after LANTransport.Close()")
	}

	conn, dialErr := net.DialTimeout("tcp", boundAddr, 200*time.Millisecond)
	if dialErr == nil {
		_ = conn.Close()
		t.Fatalf("expected dial to closed LAN listener %q to fail", boundAddr)
	}
}
