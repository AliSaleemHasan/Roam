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
	case strings.Contains(msg, "remote address required"):
		return "Pass --owner with the Tailscale login, not the machine name."
	case strings.Contains(msg, "has no reachable host"):
		return "The listener is inside the tailnet. Run roam up --lan --bind-lan."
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
