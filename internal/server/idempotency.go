package server

import (
	"bytes"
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

type responseCaptureWriter struct {
	dst         http.ResponseWriter
	maxBytes    int
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
	overflowed  bool
}

func newResponseCaptureWriter() *responseCaptureWriter {
	return &responseCaptureWriter{
		header: make(http.Header),
	}
}

func newBoundedResponseCaptureWriter(dst http.ResponseWriter, maxBytes int) *responseCaptureWriter {
	return &responseCaptureWriter{
		dst:      dst,
		maxBytes: maxBytes,
		header:   make(http.Header),
	}
}

func (w *responseCaptureWriter) Header() http.Header {
	if w.overflowed && w.dst != nil {
		return w.dst.Header()
	}
	return w.header
}

func (w *responseCaptureWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.status = code
	w.wroteHeader = true
}

func (w *responseCaptureWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.overflowed {
		if w.dst != nil {
			return w.dst.Write(p)
		}
		return len(p), nil
	}
	if w.maxBytes > 0 && w.body.Len()+len(p) > w.maxBytes {
		w.overflowed = true
		if w.dst != nil {
			copyHeaders(w.dst.Header(), w.header)
			w.dst.WriteHeader(w.statusCode())
			if w.body.Len() > 0 {
				if _, err := w.dst.Write(w.body.Bytes()); err != nil {
					w.body.Reset()
					return 0, err
				}
				w.body.Reset()
			}
			return w.dst.Write(p)
		}
		w.body.Reset()
		return len(p), nil
	}
	return w.body.Write(p)
}

func (w *responseCaptureWriter) statusCode() int {
	if !w.wroteHeader {
		return http.StatusOK
	}
	return w.status
}

func (w *responseCaptureWriter) writeTo(dst http.ResponseWriter) {
	if w.overflowed {
		return
	}
	copyHeaders(dst.Header(), w.header)
	dst.WriteHeader(w.statusCode())
	if w.body.Len() > 0 {
		_, _ = dst.Write(w.body.Bytes())
	}
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		dst.Del(k)
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}
