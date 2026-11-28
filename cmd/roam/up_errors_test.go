package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
)

func TestUpOwnerLookupWithoutRemoteAddressNamesTailscaleLogin(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	_, err = transport.BootstrapOwner(ctx, st, staticWhoIs{login: testOwnerLogin}, transport.OwnerBootstrapOptions{})
	if err == nil {
		t.Fatal("owner lookup with no remote address succeeded, want an error")
	}
	msg := WrapUpError(err).Error()
	for _, part := range []string{"remote address required", "--owner", "Tailscale login", "machine name"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("owner lookup error %q missing %q", msg, part)
		}
	}
}

func TestUpListenAddr443NamesTailnetAndLANCommand(t *testing.T) {
	_, err := absoluteBase("https", ":443")
	if err == nil {
		t.Fatal(`listen address ":443" succeeded, want an error`)
	}
	msg := WrapUpError(err).Error()
	for _, part := range []string{"has no reachable host", "roam up --lan --bind-lan", "inside the tailnet"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("listen address :443 error %q missing %q", msg, part)
		}
	}
}

func TestUpHTTPSAdminErrorNamesMagicDNSAndCertificates(t *testing.T) {
	err := errors.New(`tsnet listen tls ":443": you must enable HTTPS in the admin panel: https://login.tailscale.com/admin/dns`)
	msg := WrapUpError(err).Error()
	for _, part := range []string{"you must enable HTTPS in the admin panel", "MagicDNS", "HTTPS Certificates"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("wrapped HTTPS error %q missing %q", msg, part)
		}
	}
}

func TestUpBindLANWithoutLANNamesFullCommand(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCmd(context.Background(), "up", "--bind-lan", "--config-dir", t.TempDir())
	out := stdout + stderr
	if code == 0 {
		t.Fatalf("roam up --bind-lan without --lan exit = 0, want failure\n%s", out)
	}
	for _, part := range []string{"--bind-lan requires --lan", "roam up --lan --bind-lan"} {
		if !strings.Contains(out, part) {
			t.Fatalf("roam up --bind-lan without --lan output %q missing %q", out, part)
		}
	}
}

func TestUpAddrWithoutLANNamesFlag(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCmd(context.Background(), "up", "--addr", "127.0.0.1:9", "--config-dir", t.TempDir())
	out := stdout + stderr
	if code == 0 {
		t.Fatalf("roam up --addr without --lan exit = 0, want failure\n%s", out)
	}
	if !strings.Contains(out, "--addr requires --lan") {
		t.Fatalf("roam up --addr without --lan output %q missing %q", out, "--addr requires --lan")
	}
}

func TestUpLANWithoutOwnerNamesOwnerFlag(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCmd(context.Background(), "up", "--lan", "--config-dir", t.TempDir())
	out := stdout + stderr
	if code == 0 {
		t.Fatalf("roam up --lan without --owner exit = 0, want failure\n%s", out)
	}
	if !strings.Contains(out, "--owner") {
		t.Fatalf("roam up --lan without --owner output %q missing %q", out, "--owner")
	}
}

func TestUpNoPrivateLANIPv4NamesNextCheck(t *testing.T) {
	_, _, err := listenOrigins("0.0.0.0:7420", true, "")
	if err == nil {
		t.Fatal("bind-lan with no private LAN IPv4 succeeded, want an error")
	}
	msg := WrapUpError(err).Error()
	if !strings.Contains(msg, "no private LAN IPv4") {
		t.Fatalf("no private LAN IPv4 error %q missing %q", msg, "no private LAN IPv4")
	}
	lower := strings.ToLower(msg)
	namesInterface := strings.Contains(lower, "interface")
	namesAddressCheck := strings.Contains(lower, "address") &&
		(strings.Contains(lower, "check") || strings.Contains(lower, "assign") || strings.Contains(lower, "configured"))
	if !namesInterface && !namesAddressCheck {
		t.Fatalf("no private LAN IPv4 error %q missing a next check of the interface or address", msg)
	}
}
