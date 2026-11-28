package auth

import (
	"net/http"
	"net/url"
	"strings"
)

// OriginMiddleware enforces an exact Origin host match against allowedHosts on
// all mutating HTTP requests (POST, PATCH, DELETE, PUT) and WebSocket upgrade
// requests. A single empty host, or no hosts, compares Origin to the request
// Host. Multiple hosts allow any exact match. Mismatches and missing Origin
// headers are rejected with 403 Forbidden.
func OriginMiddleware(allowedHosts ...string) func(http.Handler) http.Handler {
	configured := make([]string, 0, len(allowedHosts))
	for _, host := range allowedHosts {
		host = strings.TrimSpace(host)
		if host != "" {
			configured = append(configured, host)
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !requiresOriginCheck(r) {
				next.ServeHTTP(w, r)
				return
			}

			expected := configured
			if len(expected) == 0 {
				host := strings.TrimSpace(r.Host)
				if host == "" {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				expected = []string{host}
			}

			origins := r.Header.Values("Origin")
			if len(origins) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			if !isAllowedOrigin(origins[0], expected) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func requiresOriginCheck(r *http.Request) bool {
	if isWebSocketUpgrade(r) {
		return true
	}
	switch r.Method {
	case http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodPut:
		return true
	default:
		return false
	}
}

func isWebSocketUpgrade(r *http.Request) bool {
	for _, val := range r.Header.Values("Upgrade") {
		for _, part := range strings.Split(val, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "websocket") {
				return true
			}
		}
	}
	return false
}

func isAllowedOrigin(rawOrigin string, expectedHosts []string) bool {
	rawOrigin = strings.TrimSpace(rawOrigin)
	if rawOrigin == "" {
		return false
	}

	u, err := url.Parse(rawOrigin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.User != nil || u.Host == "" {
		return false
	}
	if u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}

	for _, expectedHost := range expectedHosts {
		if strings.EqualFold(u.Host, expectedHost) {
			return true
		}
	}
	return false
}
