package main

import (
	"strings"
	"testing"
)

func TestTailnetListenAddrUsesCertDomain(t *testing.T) {
	got := tailnetListenAddr(":443", []string{"roam.example.ts.net."})
	if got != "roam.example.ts.net:443" {
		t.Fatalf("tailnetListenAddr = %q", got)
	}
	base, err := absoluteBase("https", got)
	if err != nil {
		t.Fatalf("absoluteBase: %v", err)
	}
	if base != "https://roam.example.ts.net" {
		t.Fatalf("base = %q", base)
	}
	if origin := originHost(got); origin != "roam.example.ts.net" {
		t.Fatalf("origin = %q", origin)
	}
	if !strings.HasPrefix(base+"/pair?code=token", "https://roam.example.ts.net/pair?code=") {
		t.Fatalf("pair URL = %s", base)
	}
}

func TestTailnetListenAddrKeepsExplicitHost(t *testing.T) {
	got := tailnetListenAddr("127.0.0.1:7420", []string{"roam.example.ts.net"})
	if got != "127.0.0.1:7420" {
		t.Fatalf("tailnetListenAddr = %q", got)
	}
}
