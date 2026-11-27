package server

import (
	"context"
	"net/http"
	"time"

	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	// IdempotencyKeyHeader carries the caller-generated idempotency key on mutating POST routes.
	IdempotencyKeyHeader = "Idempotency-Key"
	// DefaultIdempotencyTTL is the retention period for cached idempotent POST responses.
	DefaultIdempotencyTTL = 24 * time.Hour
)

// IdempotencyStore is the persistence subset required by IdempotencyMiddleware.
// *store.SQLiteStore satisfies this interface directly.
type IdempotencyStore interface {
	GetIdempotencyKey(ctx context.Context, key string) (store.IdempotencyKey, error)
	PutIdempotencyKey(ctx context.Context, k store.IdempotencyKey) error
}

// IdempotencyMiddleware deduplicates mutating POST requests using Idempotency-Key,
// replaying cached status and JSON bodies on retries and persisting new responses with a 24h TTL.
func IdempotencyMiddleware(st IdempotencyStore) func(http.Handler) http.Handler {
	// Stub for TDD Red phase.
	return func(next http.Handler) http.Handler {
		return next
	}
}
