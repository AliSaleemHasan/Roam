package auth

import (
	"context"
	"net/http"

	"github.com/AliSaleemHasan/roam/internal/transport"
)

// WhoIsMiddleware enforces per-request Tailscale WhoIs verification against the
// locked owner login, rejecting non-owner users, shared nodes, tagged nodes,
// and lookup failures with 403 Forbidden before invoking the next handler.
func WhoIsMiddleware(client transport.WhoIsClient, ownerLogin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "not implemented", http.StatusNotImplemented)
		})
	}
}

// WithIdentity attaches a verified Tailscale WhoIsIdentity to ctx.
func WithIdentity(ctx context.Context, id transport.WhoIsIdentity) context.Context {
	return ctx
}

// IdentityFromContext retrieves the verified Tailscale WhoIsIdentity from ctx.
func IdentityFromContext(ctx context.Context) (transport.WhoIsIdentity, bool) {
	return transport.WhoIsIdentity{}, false
}

// OriginMiddleware enforces an exact Origin host match against allowedHost on
// all mutating HTTP requests (POST, PATCH, DELETE) and WebSocket upgrade
// requests, rejecting mismatches or missing Origin headers with 403 Forbidden.
func OriginMiddleware(allowedHost string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "not implemented", http.StatusNotImplemented)
		})
	}
}
