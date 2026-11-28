package transport_test

import (
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/transport"
)

const tailscaleLoginURL = "https://login.tailscale.com/a/abc123def456"

func TestAuthURLHandlerDedupsRepeatedLoginURL(t *testing.T) {
	var got []string
	tr := newTSNetAuthTransport(t, func(url string) {
		got = append(got, url)
	})

	tr.DeliverBrowseToURL(tailscaleLoginURL)
	tr.DeliverBrowseToURL(tailscaleLoginURL)
	tr.UserLogf("%s", "To start this tsnet server, restart with TS_AUTHKEY set, or go to: "+tailscaleLoginURL)
	if len(got) != 1 || got[0] != tailscaleLoginURL {
		t.Fatalf("AuthURLHandler calls = %#v, want one %q", got, tailscaleLoginURL)
	}

	const nextURL = "https://login.tailscale.com/a/next789"
	tr.DeliverBrowseToURL(nextURL)
	if len(got) != 2 || got[0] != tailscaleLoginURL || got[1] != nextURL {
		t.Fatalf("AuthURLHandler calls = %#v, want [%q %q]", got, tailscaleLoginURL, nextURL)
	}
}

func TestUserLogfExtractsTailscaleLoginURL(t *testing.T) {
	var got []string
	tr := newTSNetAuthTransport(t, func(url string) {
		got = append(got, url)
	})

	tr.UserLogf("%s", "the state is needslogin; running startLoginInteractive")
	if len(got) != 0 {
		t.Fatalf("AuthURLHandler after needslogin log = %#v, want none", got)
	}

	tr.UserLogf("%s", "To start this tsnet server, restart with TS_AUTHKEY set, or go to: "+tailscaleLoginURL)
	if len(got) != 1 || got[0] != tailscaleLoginURL {
		t.Fatalf("AuthURLHandler = %#v, want [%q]", got, tailscaleLoginURL)
	}
}

func TestFormatAuthStallHintWhenListenTLSNotFinished(t *testing.T) {
	const want = "Tailscale login still waiting after 15s: ListenTLS has not finished. Check internet, VPN, and firewall, or pass TS_AUTHKEY."

	if got := transport.FormatAuthStallHint(15*time.Second, false); got != want {
		t.Fatalf("FormatAuthStallHint(15s, ListenTLS not finished) = %q, want %q", got, want)
	}
	if got := transport.FormatAuthStallHint(15*time.Second, true); got != "" {
		t.Fatalf("FormatAuthStallHint(15s, ListenTLS finished) = %q, want empty", got)
	}
	if got := transport.FormatAuthStallHint(14*time.Second, false); got != "" {
		t.Fatalf("FormatAuthStallHint(14s, ListenTLS not finished) = %q, want empty", got)
	}
}

func newTSNetAuthTransport(t *testing.T, handler func(string)) *transport.TSNetTransport {
	t.Helper()
	tr, err := transport.NewTSNetTransport(transport.TSNetConfig{
		StateDir:       t.TempDir(),
		Verbose:        false,
		AuthURLHandler: handler,
	})
	if err != nil {
		t.Fatalf("NewTSNetTransport: %v", err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}
