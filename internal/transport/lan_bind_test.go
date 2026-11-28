package transport_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/transport"
)

func TestBindLANSelectsPrivateIPv4(t *testing.T) {
	ip, err := transport.DetectPrivateIPv4()
	if err != nil {
		t.Fatalf("DetectPrivateIPv4: %v", err)
	}
	ip = ip.To4()
	if !privateIPv4(ip) {
		t.Fatalf("DetectPrivateIPv4 = %v, want a non-loopback private IPv4", ip)
	}
	locals, err := localNonLoopbackIPv4s()
	if err != nil {
		t.Fatalf("InterfaceAddrs: %v", err)
	}
	if _, ok := locals[ip.String()]; !ok {
		t.Fatalf("DetectPrivateIPv4 = %v, want an address assigned on a local non-loopback interface", ip)
	}

	idle, err := transport.NewLANTransport(transport.LANConfig{BindLAN: true})
	if err != nil {
		t.Fatalf("NewLANTransport BindLAN: %v", err)
	}
	t.Cleanup(func() { _ = idle.Close() })
	if got := idle.Addr(); got != "0.0.0.0:7420" {
		t.Fatalf("BindLAN default listen address = %q, want 0.0.0.0:7420", got)
	}
	if got := idle.LANIPv4(); got != ip.String() {
		t.Fatalf("LANIPv4 = %q, want detected private IPv4 %s", got, ip)
	}

	bound, err := transport.NewLANTransport(transport.LANConfig{
		BindLAN: true,
		Addr:    "0.0.0.0:0",
	})
	if err != nil {
		t.Fatalf("NewLANTransport explicit wildcard: %v", err)
	}
	t.Cleanup(func() { _ = bound.Close() })

	ln, err := bound.Listen(context.Background())
	if err != nil {
		t.Fatalf("Listen BindLAN: %v", err)
	}
	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("bound addr %q: %v", ln.Addr(), err)
	}
	if host != "0.0.0.0" {
		t.Fatalf("BindLAN bound host = %q, want 0.0.0.0", host)
	}
	if got := bound.LANIPv4(); got != ip.String() {
		t.Fatalf("bound LANIPv4 = %q, want %s", got, ip)
	}

	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), time.Second)
	if err != nil {
		t.Fatalf("wildcard listener not reachable on 127.0.0.1:%s: %v", port, err)
	}
	_ = conn.Close()
}

func privateIPv4(ip net.IP) bool {
	if ip == nil || ip.To4() == nil {
		return false
	}
	return ip.IsPrivate() && !ip.IsLoopback() && !ip.IsUnspecified()
}

func localNonLoopbackIPv4s() (map[string]struct{}, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	listed := make(map[string]struct{})
	for _, addr := range addrs {
		ip, ok := assignedIPv4(addr)
		if ok {
			listed[ip.String()] = struct{}{}
		}
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	local := make(map[string]struct{})
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		ifaceAddrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range ifaceAddrs {
			ip, ok := assignedIPv4(addr)
			if !ok {
				continue
			}
			if _, inTable := listed[ip.String()]; !inTable {
				continue
			}
			local[ip.String()] = struct{}{}
		}
	}
	return local, nil
}

func assignedIPv4(addr net.Addr) (net.IP, bool) {
	var ip net.IP
	switch a := addr.(type) {
	case *net.IPNet:
		ip = a.IP
	case *net.IPAddr:
		ip = a.IP
	default:
		return nil, false
	}
	ip = ip.To4()
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return nil, false
	}
	return ip, true
}
