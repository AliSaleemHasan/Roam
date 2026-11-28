package main

import (
	"fmt"
	"io"
	"strings"
)

// WrapUpError keeps the original failure text and, for a known roam up
// failure, adds one next action. Unknown errors are returned unchanged.
func WrapUpError(err error) error {
	if err == nil {
		return nil
	}
	hint := upNextAction(err.Error())
	if hint == "" || strings.Contains(err.Error(), hint) {
		return err
	}
	return fmt.Errorf("%w. %s", err, hint)
}

func upNextAction(msg string) string {
	switch {
	case strings.Contains(msg, "owner login does not match locked owner"):
		return ownerMismatchHint(msg)
	case strings.Contains(msg, "remote address required"):
		return "Pass --owner with the Tailscale login from the admin console, not the machine name. The browser address is later https://roam.<tailnet>.ts.net."
	case strings.Contains(msg, "has no reachable host"):
		return "The listener is inside the tailnet, so :443 has no browser host. Leave roam up running and open the https://roam.<tailnet>.ts.net/pair?code= line printed above, or scan its QR. Opening the site without that code shows Missing pairing code. Do not pass that name to --owner. Run roam up --lan --bind-lan only when the phone is on the same Wi-Fi."
	case strings.Contains(msg, "you must enable HTTPS in the admin panel"):
		return "Enable MagicDNS and HTTPS Certificates on the tailnet DNS page."
	case strings.Contains(msg, "--bind-lan requires --lan"):
		return "Run roam up --lan --bind-lan."
	case strings.Contains(msg, "--addr requires --lan"):
		return "Run roam up --lan --addr with the listen address."
	case strings.Contains(msg, "requires --owner"):
		return "Pass --owner with the Tailscale login, not the machine name."
	case strings.Contains(msg, "no private LAN IPv4"):
		return "Check that a network interface has an assigned private IPv4 address."
	case duplicateCertificateRefusal(msg):
		return "Wait and do not request another certificate."
	case strings.Contains(msg, "qr:") || strings.Contains(msg, "discovery:"):
		return "The server can still be running."
	default:
		return ""
	}
}

func ownerMismatchHint(msg string) string {
	hint := "Run roam up --owner with the same Tailscale login that is already locked. That login is the account email or GitHub name, not the machine name and not a name ending in .ts.net."
	got := quotedAfter(msg, "got ")
	if strings.HasSuffix(got, ".ts.net") {
		return hint + " Open https://roam." + got + " while this process is running."
	}
	return hint + " The browser address is https://roam.<tailnet>.ts.net."
}

func quotedAfter(msg, label string) string {
	i := strings.Index(msg, label)
	if i < 0 {
		return ""
	}
	rest := msg[i+len(label):]
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	rest = rest[1:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func duplicateCertificateRefusal(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "too many certificates") || strings.Contains(lower, "retry after")
}

func writeUpError(w io.Writer, err error) {
	if w == nil || err == nil {
		return
	}
	fmt.Fprintf(w, "roam up: %v\n", WrapUpError(err))
}

func writeUpPartError(w io.Writer, part string, err error) {
	if err == nil {
		return
	}
	if part != "" && !strings.Contains(err.Error(), part+":") {
		err = fmt.Errorf("%s: %w", part, err)
	}
	writeUpError(w, err)
}
