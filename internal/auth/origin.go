package auth

import (
	"net/http"
	"net/url"
	"strings"
)

// OriginMiddleware enforces an exact Origin host match against allowedHost on
// all mutating HTTP requests (POST, PATCH, DELETE, PUT) and WebSocket upgrade
// requests, rejecting mismatches or missing Origin headers with 403 Forbidden.
func OriginMiddleware(allowedHost string) func(http.Handler) http.Handler {
	configuredHost := strings.TrimSpace(allowedHost)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !requiresOriginCheck(r) {
				next.ServeHTTP(w, r)
				return
			}

			expectedHost := configuredHost
			if expectedHost == "" {
				expectedHost = strings.TrimSpace(r.Host)
			}
			if expectedHost == "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			origins := r.Header.Values("Origin")
			if len(origins) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			if !isAllowedOrigin(origins[0], expectedHost) {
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

func isAllowedOrigin(rawOrigin, expectedHost string) bool {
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

	return strings.EqualFold(u.Host, expectedHost)
}
