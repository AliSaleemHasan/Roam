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

const (
	defaultLANAddr     = "127.0.0.1:0"
	defaultBindLANAddr = "0.0.0.0:7420"
)

type LANConfig struct {
	Addr    string
	BindLAN bool
	Logger  *slog.Logger
}

type LANTransport struct {
	configAddr string
	logger     *slog.Logger
	bindLAN    bool
	lanIP      string

	mu        sync.Mutex
	ln        net.Listener
	boundAddr string
	closed    bool
}

func NewLANTransport(cfg LANConfig) (*LANTransport, error) {
	addr := strings.TrimSpace(cfg.Addr)
	var lanIP string
	if cfg.BindLAN {
		if addr == "" {
			addr = defaultBindLANAddr
		}
		ip, err := DetectPrivateIPv4()
		if err != nil {
			return nil, err
		}
		lanIP = ip.String()
	} else if addr == "" {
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
		bindLAN:    cfg.BindLAN,
		lanIP:      lanIP,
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

func (t *LANTransport) LANIPv4() string {
	return t.lanIP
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
	ln, err := lc.Listen(ctx, listenNetwork(t.configAddr), t.configAddr)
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
	if t.bindLAN {
		t.logger.Warn(
			"dev-only --bind-lan: security warning — listening on all IPv4 interfaces without Tailscale",
			slog.String("addr", boundAddr),
			slog.String("lan_ip", t.lanIP),
			slog.Bool("dev_mode", true),
		)
	}

	return ln, nil
}

func listenNetwork(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "tcp"
	}
	if host == "" || host == "0.0.0.0" {
		return "tcp4"
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return "tcp"
	}
	if ip.To4() != nil {
		return "tcp4"
	}
	return "tcp6"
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

// DetectPrivateIPv4 returns a private IPv4 address assigned to a local
// non-loopback interface. Physical LAN addresses are preferred over virtual,
// tunnel, and container interfaces so a phone on the same Wi-Fi can reach it.
func DetectPrivateIPv4() (net.IP, error) {
	listed, err := interfaceIPv4Set()
	if err != nil {
		return nil, fmt.Errorf("detect private ipv4: %w", err)
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("detect private ipv4: %w", err)
	}

	var best net.IP
	bestScore := -1
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		base := ifaceScore(iface)
		for _, addr := range addrs {
			ip := assignedPrivateIPv4(addr)
			if ip == nil {
				continue
			}
			if _, ok := listed[ip.String()]; !ok {
				continue
			}
			score := base + privatePrefixScore(ip)
			if best == nil || score > bestScore || (score == bestScore && ip.String() < best.String()) {
				best = ip
				bestScore = score
			}
		}
	}
	if best == nil {
		return nil, errors.New("no private IPv4 address on a local non-loopback interface")
	}
	return best, nil
}

func interfaceIPv4Set() (map[string]struct{}, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{})
	for _, addr := range addrs {
		ip := assignedIPv4(addr)
		if ip == nil {
			continue
		}
		set[ip.String()] = struct{}{}
	}
	return set, nil
}

func assignedIPv4(addr net.Addr) net.IP {
	var ip net.IP
	switch a := addr.(type) {
	case *net.IPNet:
		ip = a.IP
	case *net.IPAddr:
		ip = a.IP
	default:
		return nil
	}
	ip = ip.To4()
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return nil
	}
	return append(net.IP(nil), ip...)
}

func assignedPrivateIPv4(addr net.Addr) net.IP {
	ip := assignedIPv4(addr)
	if ip == nil || !ip.IsPrivate() {
		return nil
	}
	return ip
}

func ifaceScore(iface net.Interface) int {
	score := 0
	if iface.Flags&net.FlagUp != 0 {
		score += 100
	}
	if iface.Flags&net.FlagBroadcast != 0 {
		score += 20
	}
	if !virtualIface(iface.Name) {
		score += 40
	}
	return score
}

func privatePrefixScore(ip net.IP) int {
	switch {
	case ip[0] == 192 && ip[1] == 168:
		return 30
	case ip[0] == 10:
		return 20
	default:
		return 10
	}
}

func virtualIface(name string) bool {
	n := strings.ToLower(name)
	switch {
	case strings.HasPrefix(n, "docker"),
		strings.HasPrefix(n, "br-"),
		strings.HasPrefix(n, "veth"),
		strings.HasPrefix(n, "virbr"),
		strings.HasPrefix(n, "cni"),
		strings.HasPrefix(n, "flannel"),
		strings.HasPrefix(n, "podman"),
		strings.HasPrefix(n, "vboxnet"),
		strings.HasPrefix(n, "vmnet"),
		strings.HasPrefix(n, "tun"),
		strings.HasPrefix(n, "tap"),
		strings.HasPrefix(n, "tailscale"),
		strings.HasPrefix(n, "nordlynx"),
		strings.HasPrefix(n, "zt"),
		strings.HasPrefix(n, "wg"),
		strings.HasPrefix(n, "awdl"),
		strings.HasPrefix(n, "llw"),
		strings.HasPrefix(n, "utun"),
		strings.HasPrefix(n, "kube"),
		strings.HasPrefix(n, "cali"),
		strings.HasPrefix(n, "lxc"),
		strings.HasPrefix(n, "nerdctl"):
		return true
	default:
		return false
	}
}
