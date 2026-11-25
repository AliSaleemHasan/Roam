package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/transport"
)

type identityContextKey struct{}

// WhoIsMiddleware enforces per-request Tailscale WhoIs verification against the
// locked owner login, rejecting non-owner users, shared nodes, tagged nodes,
// and lookup failures with 403 Forbidden before invoking the next handler.
func WhoIsMiddleware(client transport.WhoIsClient, ownerLogin string) func(http.Handler) http.Handler {
	expectedOwner := strings.TrimSpace(ownerLogin)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if client == nil || expectedOwner == "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			id, err := client.WhoIs(r.Context(), r.RemoteAddr)
			if err != nil {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if id.IsShared || id.IsTagged {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			login := strings.TrimSpace(id.LoginName)
			if login == "" || !strings.EqualFold(login, expectedOwner) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			id.LoginName = login
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), id)))
		})
	}
}

// WithIdentity attaches a verified Tailscale WhoIsIdentity to ctx.
func WithIdentity(ctx context.Context, id transport.WhoIsIdentity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, id)
}

// IdentityFromContext retrieves the verified Tailscale WhoIsIdentity from ctx.
func IdentityFromContext(ctx context.Context) (transport.WhoIsIdentity, bool) {
	if ctx == nil {
		return transport.WhoIsIdentity{}, false
	}
	id, ok := ctx.Value(identityContextKey{}).(transport.WhoIsIdentity)
	return id, ok
}
