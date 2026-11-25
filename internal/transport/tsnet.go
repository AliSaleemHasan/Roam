package transport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/AliSaleemHasan/roam/internal/config"
	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

const (
	defaultTSNetHostname = "roam"
	defaultTSNetAddr     = ":443"
	tsnetStateSubdir     = "tsnet"
)

var (
	ErrFunnelDisabled = errors.New("transport: Tailscale Funnel is permanently disabled")
	ErrWildcardBind   = errors.New("transport: wildcard bind address is forbidden in default mode")
)

type TSNetConfig struct {
	Hostname     string
	StateDir     string
	ListenAddr   string
	EnableFunnel bool
	AuthKey      string
	ControlURL   string
	Logger       *slog.Logger
}

type TSNetTransport struct {
	stateDir   string
	listenAddr string
	logger     *slog.Logger

	mu      sync.Mutex
	server  *tsnet.Server
	ln      net.Listener
	started bool
	closed  bool
}

func NewTSNetTransport(cfg TSNetConfig) (*TSNetTransport, error) {
	if cfg.EnableFunnel {
		return nil, ErrFunnelDisabled
	}

	listenAddr := strings.TrimSpace(cfg.ListenAddr)
	if listenAddr == "" {
		listenAddr = defaultTSNetAddr
	}
	if err := validateTSNetListenAddr(listenAddr); err != nil {
		return nil, err
	}

	stateDir, err := resolveTSNetStateDir(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create tsnet state directory %q: %w", stateDir, err)
	}

	hostname := strings.TrimSpace(cfg.Hostname)
	if hostname == "" {
		hostname = defaultTSNetHostname
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	srv := &tsnet.Server{
		Hostname:   hostname,
		Dir:        stateDir,
		AuthKey:    cfg.AuthKey,
		ControlURL: cfg.ControlURL,
	}

	return &TSNetTransport{
		stateDir:   stateDir,
		listenAddr: listenAddr,
		logger:     logger,
		server:     srv,
	}, nil
}

func (t *TSNetTransport) StateDir() string {
	return t.stateDir
}

func (t *TSNetTransport) ListenAddr() string {
	return t.listenAddr
}

func (t *TSNetTransport) FunnelEnabled() bool {
	return false
}

func (t *TSNetTransport) DevMode() bool {
	return false
}

func (t *TSNetTransport) ListenTLS(ctx context.Context) (net.Listener, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, net.ErrClosed
	}
	if t.ln != nil {
		ln := t.ln
		t.mu.Unlock()
		return ln, nil
	}
	srv := t.server
	t.started = true
	t.mu.Unlock()

	if _, err := srv.Up(ctx); err != nil {
		return nil, fmt.Errorf("tsnet up: %w", err)
	}

	ln, err := srv.ListenTLS("tcp", t.listenAddr)
	if err != nil {
		return nil, fmt.Errorf("tsnet listen tls %q: %w", t.listenAddr, err)
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		_ = ln.Close()
		return nil, net.ErrClosed
	}
	t.ln = ln
	t.mu.Unlock()

	return ln, nil
}

func (t *TSNetTransport) WhoIsClient(ctx context.Context) (WhoIsClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, net.ErrClosed
	}
	srv := t.server
	t.started = true
	t.mu.Unlock()

	lc, err := srv.LocalClient()
	if err != nil {
		return nil, fmt.Errorf("tsnet local client: %w", err)
	}
	return &localWhoIsAdapter{client: lc}, nil
}

func (t *TSNetTransport) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	ln := t.ln
	t.ln = nil
	started := t.started
	srv := t.server
	t.mu.Unlock()

	var errs []error
	if ln != nil {
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}
	if started && srv != nil {
		if err := srv.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type localWhoIsAdapter struct {
	client *local.Client
}

func (a *localWhoIsAdapter) WhoIs(ctx context.Context, remoteAddr string) (WhoIsIdentity, error) {
	resp, err := a.client.WhoIs(ctx, remoteAddr)
	if err != nil {
		return WhoIsIdentity{}, err
	}
	if resp == nil || resp.Node == nil || resp.UserProfile == nil {
		return WhoIsIdentity{}, errors.New("transport: incomplete whois response")
	}
	return WhoIsIdentity{
		LoginName: resp.UserProfile.LoginName,
		IsShared:  resp.Node.Sharer != 0,
		IsTagged:  resp.Node.IsTagged(),
	}, nil
}

func resolveTSNetStateDir(base string) (string, error) {
	trimmed := strings.TrimSpace(base)
	if trimmed == "" {
		defaultDir, err := config.DefaultDir()
		if err != nil {
			return "", fmt.Errorf("resolve default config directory: %w", err)
		}
		trimmed = defaultDir
	}
	return filepath.Join(trimmed, tsnetStateSubdir), nil
}

func validateTSNetListenAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		bare := strings.Trim(addr, "[]")
		if ip := net.ParseIP(bare); ip != nil && ip.IsUnspecified() {
			return fmt.Errorf("%w: %q", ErrWildcardBind, addr)
		}
		return fmt.Errorf("invalid tsnet listen address %q: %w", addr, err)
	}
	if port == "" {
		return fmt.Errorf("invalid tsnet listen address %q: missing port", addr)
	}
	if host == "" {
		return nil
	}
	if host == "*" {
		return fmt.Errorf("%w: %q", ErrWildcardBind, addr)
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		return fmt.Errorf("%w: %q", ErrWildcardBind, addr)
	}
	return nil
}
