package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const (
	DefaultMaxJSONBodyBytes      int64 = 1 << 20
	DefaultMaxMultipartBodyBytes int64 = 15 << 20
)

type MeResponse struct {
	DeviceID      string `json:"device_id"`
	TailscaleUser string `json:"tailscale_user"`
	PairedAt      int64  `json:"paired_at"`
}

type RouterConfig struct {
	Store                 store.Store
	WhoIs                 transport.WhoIsClient
	OwnerLogin            string
	Pairing               *auth.PairingService
	AllowedOriginHost     string
	AllowedOriginHosts    []string
	MaxJSONBodyBytes      int64
	MaxMultipartBodyBytes int64
	MountAPI              func(r chi.Router)
}

func BodyLimitMiddleware(maxJSONBytes, maxMultipartBytes int64) func(http.Handler) http.Handler {
	if maxJSONBytes <= 0 {
		maxJSONBytes = DefaultMaxJSONBodyBytes
	}
	if maxMultipartBytes <= 0 {
		maxMultipartBytes = DefaultMaxMultipartBodyBytes
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := maxJSONBytes
			if isMultipartRequest(r) {
				limit = maxMultipartBytes
			}

			if r.ContentLength > limit {
				WriteProblem(
					w,
					http.StatusRequestEntityTooLarge,
					"PAYLOAD_TOO_LARGE",
					http.StatusText(http.StatusRequestEntityTooLarge),
					"request body exceeds maximum allowed size",
					requestIDFromRequest(r),
				)
				return
			}

			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}

			next.ServeHTTP(w, r)
		})
	}
}

func NewRouter(cfg RouterConfig) (chi.Router, error) {
	if cfg.WhoIs == nil {
		return nil, errors.New("server: WhoIs client must not be nil")
	}
	if strings.TrimSpace(cfg.OwnerLogin) == "" {
		return nil, errors.New("server: OwnerLogin must not be empty")
	}
	if cfg.Pairing == nil {
		return nil, errors.New("server: Pairing service must not be nil")
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(recovererMiddleware)
	r.Use(BodyLimitMiddleware(cfg.MaxJSONBodyBytes, cfg.MaxMultipartBodyBytes))

	r.NotFound(handleNotFound)
	r.MethodNotAllowed(handleMethodNotAllowed)

	r.Get("/healthz", handleHealthz)

	r.Route("/api/v1", func(api chi.Router) {
		api.NotFound(handleNotFound)
		api.MethodNotAllowed(handleMethodNotAllowed)

		api.Use(wrapAuthMiddleware(
			auth.WhoIsMiddleware(cfg.WhoIs, cfg.OwnerLogin),
			"FORBIDDEN",
			"tailscale identity verification failed",
		))

		api.Post("/pair", adaptPlainTextErrorHandler(http.HandlerFunc(cfg.Pairing.HandlePair)))

		api.Group(func(authed chi.Router) {
			authed.Use(wrapAuthMiddleware(
				cfg.Pairing.RequireDeviceCookie,
				"UNAUTHORIZED",
				"valid device cookie required",
			))
			authed.Use(wrapAuthMiddleware(
				originMiddleware(cfg.AllowedOriginHost, cfg.AllowedOriginHosts),
				"FORBIDDEN",
				"origin not allowed",
			))
			authed.Use(IdempotencyMiddleware(cfg.Store))

			authed.Get("/me", handleMe)

			if cfg.MountAPI != nil {
				cfg.MountAPI(authed)
			}
		})
	})

	return r, nil
}

func originMiddleware(allowedHost string, allowedHosts []string) func(http.Handler) http.Handler {
	hosts := make([]string, 0, len(allowedHosts)+1)
	if host := strings.TrimSpace(allowedHost); host != "" {
		hosts = append(hosts, host)
	}
	for _, host := range allowedHosts {
		if host = strings.TrimSpace(host); host != "" {
			hosts = append(hosts, host)
		}
	}
	return auth.OriginMiddleware(hosts...)
}

func recovererMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			WriteProblem(
				w,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				http.StatusText(http.StatusInternalServerError),
				"an unexpected internal error occurred",
				requestIDFromRequest(r),
			)
		}()
		next.ServeHTTP(w, r)
	})
}

func wrapAuthMiddleware(mw func(http.Handler) http.Handler, defaultCode, defaultDetail string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calledNext := false
			rec := newResponseCaptureWriter()

			wrappedNext := http.HandlerFunc(func(_ http.ResponseWriter, nr *http.Request) {
				calledNext = true
				next.ServeHTTP(w, nr)
			})

			mw(wrappedNext).ServeHTTP(rec, r)
			if calledNext {
				return
			}

			status := rec.statusCode()
			if strings.HasPrefix(rec.header.Get("Content-Type"), ProblemContentType) {
				rec.writeTo(w)
				return
			}

			detail := strings.TrimSpace(rec.body.String())
			if detail == "" {
				detail = defaultDetail
			}
			code := defaultCode
			if status >= http.StatusInternalServerError || code == "" {
				code = problemCodeForStatus(status)
			}
			WriteProblem(w, status, code, http.StatusText(status), detail, requestIDFromRequest(r))
		})
	}
}

func adaptPlainTextErrorHandler(h http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := newResponseCaptureWriter()
		h.ServeHTTP(rec, r)

		status := rec.statusCode()
		if status < http.StatusBadRequest || strings.HasPrefix(rec.header.Get("Content-Type"), ProblemContentType) {
			rec.writeTo(w)
			return
		}

		detail := strings.TrimSpace(rec.body.String())
		WriteProblem(w, status, problemCodeForStatus(status), http.StatusText(status), detail, requestIDFromRequest(r))
	}
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	device, ok := auth.DeviceFromContext(r.Context())
	if !ok {
		WriteProblem(
			w,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			http.StatusText(http.StatusUnauthorized),
			"device identity missing from request context",
			requestIDFromRequest(r),
		)
		return
	}

	tailscaleUser := strings.TrimSpace(device.TailscaleUser)
	if tailscaleUser == "" {
		if id, ok := auth.IdentityFromContext(r.Context()); ok {
			tailscaleUser = strings.TrimSpace(id.LoginName)
		}
	}

	pairedAt := device.ExpiresAt - int64(auth.DeviceCookieTTL.Seconds())
	if pairedAt <= 0 {
		pairedAt = device.ExpiresAt
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(MeResponse{
		DeviceID:      device.ID,
		TailscaleUser: tailscaleUser,
		PairedAt:      pairedAt,
	})
}

func handleNotFound(w http.ResponseWriter, r *http.Request) {
	WriteProblem(
		w,
		http.StatusNotFound,
		"NOT_FOUND",
		http.StatusText(http.StatusNotFound),
		"the requested resource was not found",
		requestIDFromRequest(r),
	)
}

func handleMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	WriteProblem(
		w,
		http.StatusMethodNotAllowed,
		"METHOD_NOT_ALLOWED",
		http.StatusText(http.StatusMethodNotAllowed),
		"method not allowed for this resource",
		requestIDFromRequest(r),
	)
}

func isMultipartRequest(r *http.Request) bool {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return strings.HasPrefix(strings.ToLower(ct), "multipart/")
	}
	return strings.HasPrefix(strings.ToLower(mediaType), "multipart/")
}

func requestIDFromRequest(r *http.Request) string {
	if r != nil {
		if id := strings.TrimSpace(middleware.GetReqID(r.Context())); id != "" {
			return id
		}
		if id := strings.TrimSpace(r.Header.Get("X-Request-Id")); id != "" {
			return id
		}
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return "req-" + hex.EncodeToString(buf[:])
	}
	return "req-unknown"
}
