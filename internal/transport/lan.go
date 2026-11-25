package transport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
)

const defaultLANAddr = "127.0.0.1:0"

type LANConfig struct {
	Addr   string
	Logger *slog.Logger
}

type LANTransport struct {
	configAddr string
	logger     *slog.Logger

	mu        sync.Mutex
	ln        net.Listener
	boundAddr string
	closed    bool
}

func NewLANTransport(cfg LANConfig) (*LANTransport, error) {
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		addr = defaultLANAddr
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("invalid lan listen address %q: %w", addr, err)
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	return &LANTransport{
		configAddr: addr,
		logger:     logger,
	}, nil
}

func (t *LANTransport) DevMode() bool {
	return true
}

func (t *LANTransport) Addr() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.boundAddr != "" {
		return t.boundAddr
	}
	return t.configAddr
}

func (t *LANTransport) Listen(ctx context.Context) (net.Listener, error) {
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
	t.mu.Unlock()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", t.configAddr)
	if err != nil {
		return nil, fmt.Errorf("lan listen %q: %w", t.configAddr, err)
	}

	boundAddr := ln.Addr().String()

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		_ = ln.Close()
		return nil, net.ErrClosed
	}
	t.ln = ln
	t.boundAddr = boundAddr
	t.mu.Unlock()

	t.logger.Warn(
		"dev-only --lan mode enabled: security warning — listening without Tailscale WireGuard encryption or WhoIs auth",
		slog.String("addr", boundAddr),
		slog.Bool("dev_mode", true),
	)

	return ln, nil
}

func (t *LANTransport) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	ln := t.ln
	t.ln = nil
	t.mu.Unlock()

	if ln == nil {
		return nil
	}
	if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}
