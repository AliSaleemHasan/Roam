package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	IdempotencyKeyHeader  = "Idempotency-Key"
	DefaultIdempotencyTTL = 24 * time.Hour
)

type IdempotencyStore interface {
	GetIdempotencyKey(ctx context.Context, key string) (store.IdempotencyKey, error)
	PutIdempotencyKey(ctx context.Context, k store.IdempotencyKey) error
}

func IdempotencyMiddleware(st IdempotencyStore) func(http.Handler) http.Handler {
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

			now := time.Now().UTC()
			stored, err := st.GetIdempotencyKey(r.Context(), key)
			if err == nil && stored.ExpiresAt > now.Unix() {
				ct := "application/json"
				if stored.StatusCode >= http.StatusBadRequest {
					ct = ProblemContentType
				}
				w.Header().Set("Content-Type", ct)
				w.WriteHeader(stored.StatusCode)
				_, _ = w.Write([]byte(stored.ResponseJSON))
				return
			}
			if err != nil && !errors.Is(err, store.ErrNotFound) {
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

			rec := newResponseCaptureWriter()
			next.ServeHTTP(rec, r)

			status := rec.statusCode()
			if status < http.StatusInternalServerError {
				device, _ := auth.DeviceFromContext(r.Context())
				_ = st.PutIdempotencyKey(r.Context(), store.IdempotencyKey{
					Key:          key,
					DeviceID:     device.ID,
					Route:        r.URL.Path,
					StatusCode:   status,
					ResponseJSON: rec.body.String(),
					ExpiresAt:    now.Add(DefaultIdempotencyTTL).Unix(),
				})
			}

			rec.writeTo(w)
		})
	}
}

type responseCaptureWriter struct {
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
}

func newResponseCaptureWriter() *responseCaptureWriter {
	return &responseCaptureWriter{
		header: make(http.Header),
	}
}

func (w *responseCaptureWriter) Header() http.Header {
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
	return w.body.Write(p)
}

func (w *responseCaptureWriter) statusCode() int {
	if !w.wroteHeader {
		return http.StatusOK
	}
	return w.status
}

func (w *responseCaptureWriter) writeTo(dst http.ResponseWriter) {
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
