package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/transport"
)

func TestUpOwnerMismatchExplainsTailnetName(t *testing.T) {
	err := fmt.Errorf("%w: locked to %q, got %q", transport.ErrOwnerMismatch, "person@example.com", "example.ts.net")
	msg := WrapUpError(err).Error()
	for _, part := range []string{
		"owner login does not match locked owner",
		"same Tailscale login",
		"not a name ending in .ts.net",
		"https://roam.example.ts.net",
	} {
		if !strings.Contains(msg, part) {
			t.Fatalf("owner mismatch error %q missing %q", msg, part)
		}
	}
}

func TestUpEmptyListenHostTellsWhereToOpen(t *testing.T) {
	_, err := absoluteBase("https", ":443")
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := WrapUpError(err).Error()
	for _, part := range []string{
		"https://roam.<tailnet>.ts.net",
		"Do not pass that name to --owner",
		"same Wi-Fi",
	} {
		if !strings.Contains(msg, part) {
			t.Fatalf("listen address error %q missing %q", msg, part)
		}
	}
}
