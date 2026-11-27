package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	IdempotencyKeyHeader               = "Idempotency-Key"
	DefaultIdempotencyTTL              = 24 * time.Hour
	DefaultMaxIdempotencyResponseBytes = 1 << 20
)

type IdempotencyStore interface {
	GetIdempotencyKey(ctx context.Context, key string) (store.IdempotencyKey, error)
	PutIdempotencyKey(ctx context.Context, k store.IdempotencyKey) error
}

type idempotencyFlight struct {
	done chan struct{}
	refs int
}

type idempotencyFlights struct {
	mu sync.Mutex
	m  map[string]*idempotencyFlight
}

func newIdempotencyFlights() *idempotencyFlights {
	return &idempotencyFlights{
		m: make(map[string]*idempotencyFlight),
	}
}

func (f *idempotencyFlights) acquire(key string) (*idempotencyFlight, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if fl, ok := f.m[key]; ok {
		fl.refs++
		return fl, false
	}

	fl := &idempotencyFlight{
		done: make(chan struct{}),
		refs: 1,
	}
	f.m[key] = fl
	return fl, true
}

func (f *idempotencyFlights) finish(key string, fl *idempotencyFlight) {
	f.mu.Lock()
	if f.m[key] == fl {
		delete(f.m, key)
	}
	fl.refs--
	close(fl.done)
	f.mu.Unlock()
}

func (f *idempotencyFlights) release(key string, fl *idempotencyFlight) {
	f.mu.Lock()
	fl.refs--
	if fl.refs <= 0 && f.m[key] == fl {
		delete(f.m, key)
	}
	f.mu.Unlock()
}

func IdempotencyMiddleware(st IdempotencyStore) func(http.Handler) http.Handler {
	flights := newIdempotencyFlights()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if st == nil || r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}

			key := strings.TrimSpace(r.Header.Get(IdempotencyKeyHeader))
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			for {
				fl, isLeader := flights.acquire(key)
				if !isLeader {
					select {
					case <-fl.done:
						flights.release(key, fl)
						continue
					case <-r.Context().Done():
						flights.release(key, fl)
						WriteProblem(
							w,
							http.StatusRequestTimeout,
							"REQUEST_CANCELED",
							http.StatusText(http.StatusRequestTimeout),
							"request canceled while waiting for in-flight idempotent request",
							requestIDFromRequest(r),
						)
						return
					}
				}

				finished := false
				finishOnce := func() {
					if !finished {
						finished = true
						flights.finish(key, fl)
					}
				}
				defer finishOnce()

				now := time.Now().UTC()
				device, _ := auth.DeviceFromContext(r.Context())
				stored, err := st.GetIdempotencyKey(r.Context(), key)
				if err == nil && stored.ExpiresAt > now.Unix() {
					finishOnce()
					if (stored.DeviceID != "" && stored.DeviceID != device.ID) ||
						(stored.Route != "" && stored.Route != r.URL.Path) {
						WriteProblem(
							w,
							http.StatusConflict,
							"IDEMPOTENCY_KEY_CONFLICT",
							http.StatusText(http.StatusConflict),
							"idempotency key was already used for a different device or route",
							requestIDFromRequest(r),
						)
						return
					}
					writeReplayedResponse(w, stored)
					return
				}
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					finishOnce()
					WriteProblem(
						w,
						http.StatusInternalServerError,
						"IDEMPOTENCY_STORE_ERROR",
						http.StatusText(http.StatusInternalServerError),
						"failed to read idempotency key",
						requestIDFromRequest(r),
					)
					return
				}

				rec := newBoundedResponseCaptureWriter(w, DefaultMaxIdempotencyResponseBytes)
				next.ServeHTTP(rec, r)

				status := rec.statusCode()
				if !rec.overflowed && status < http.StatusInternalServerError {
					_ = st.PutIdempotencyKey(r.Context(), store.IdempotencyKey{
						Key:          key,
						DeviceID:     device.ID,
						Route:        r.URL.Path,
						StatusCode:   status,
						ResponseJSON: rec.body.String(),
						ExpiresAt:    now.Add(DefaultIdempotencyTTL).Unix(),
					})
				}

				finishOnce()
				rec.writeTo(w)
				return
			}
		})
	}
}

func writeReplayedResponse(w http.ResponseWriter, stored store.IdempotencyKey) {
	ct := "application/json"
	if stored.StatusCode >= http.StatusBadRequest {
		ct = ProblemContentType
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(stored.StatusCode)
	_, _ = w.Write([]byte(stored.ResponseJSON))
}
