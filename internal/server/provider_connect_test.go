package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/go-chi/chi/v5"
)

type connectProviderResponsePayload struct {
	Provider struct {
		ID      string   `json:"id"`
		BaseURL string   `json:"base_url"`
		Models  []string `json:"models"`
	} `json:"provider"`
	Capabilities capabilitiesPayload `json:"capabilities"`
}

func decodeProblemResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) server.Problem {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, server.ProblemContentType) {
		t.Fatalf("Content-Type = %q, want prefix %q (body: %s)", ct, server.ProblemContentType, rec.Body.String())
	}
	var prob server.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("decode problem+json: %v (body: %s)", err, rec.Body.String())
	}
	if prob.Status != wantStatus {
		t.Fatalf("problem.status = %d, want %d", prob.Status, wantStatus)
	}
	if wantCode != "" && prob.Code != wantCode {
		t.Fatalf("problem.code = %q, want %q (detail: %q)", prob.Code, wantCode, prob.Detail)
	}
	if strings.TrimSpace(prob.Detail) == "" {
		t.Fatalf("problem.detail is empty: %+v", prob)
	}
	return prob
}

func TestRescanAndConnectProviderEnforceAuthAndOrigin(t *testing.T) {
	var rescanCalls atomic.Int32
	var connectCalls atomic.Int32

	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:   cfg.Store,
				Catalog: server.NewLiveCatalog(server.CatalogSnapshot{}),
				Rescan: func(context.Context) error {
					rescanCalls.Add(1)
					return nil
				},
				ConnectProvider: func(context.Context, server.ConnectProviderRequest) (config.ProviderSpec, error) {
					connectCalls.Add(1)
					return config.ProviderSpec{ID: "p", BaseURL: "http://127.0.0.1:8000/v1", Models: []string{"m1"}}, nil
				},
			})
		}
	})

	endpoints := []struct {
		name string
		path string
		body string
	}{
		{name: "rescan", path: "/api/v1/capabilities/rescan", body: `{}`},
		{name: "connect_provider", path: "/api/v1/providers", body: `{"id":"local","base_url":"http://127.0.0.1:8000/v1"}`},
	}

	// Unauthenticated requests must be rejected with 401 before reaching handlers.
	for _, ep := range endpoints {
		t.Run("unauthenticated_"+ep.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net"+ep.path, strings.NewReader(ep.body))
			req.RemoteAddr = "100.64.0.2:44321"
			req.Host = "roam.tailnet.ts.net"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://roam.tailnet.ts.net")
			req.Header.Set(server.IdempotencyKeyHeader, "unauth-"+ep.name)

			rec := httptest.NewRecorder()
			fx.router.ServeHTTP(rec, req)
			decodeProblemResponse(t, rec, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}

	// Pair device, then verify cross-origin POSTs are rejected with 403.
	fx.pairDevice(t)
	for _, ep := range endpoints {
		t.Run("cross_origin_"+ep.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net"+ep.path, strings.NewReader(ep.body))
			req.RemoteAddr = "100.64.0.2:44321"
			req.Host = "roam.tailnet.ts.net"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://evil.example")
			req.Header.Set(server.IdempotencyKeyHeader, "cross-"+ep.name)
			req.AddCookie(fx.cookie)

			rec := httptest.NewRecorder()
			fx.router.ServeHTTP(rec, req)
			decodeProblemResponse(t, rec, http.StatusForbidden, "FORBIDDEN")
		})
	}

	if rescanCalls.Load() != 0 {
		t.Fatalf("Rescan hook called %d times on rejected requests, want 0", rescanCalls.Load())
	}
	if connectCalls.Load() != 0 {
		t.Fatalf("ConnectProvider hook called %d times on rejected requests, want 0", connectCalls.Load())
	}
}

func TestRescanCapabilitiesInvokesHookAndUpdatesCapabilities(t *testing.T) {
	catalog := server.NewLiveCatalog(server.CatalogSnapshot{
		Agents: []config.AgentSpec{{
			ID:       "initial-agent",
			Protocol: config.ProtocolACP,
			Command:  "initial-agent",
			Models:   []string{"m-old"},
		}},
	})

	var rescanCalls atomic.Int32
	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          cfg.Store,
				WorkspaceRoots: []string{"/workspace"},
				Catalog:        catalog,
				Rescan: func(context.Context) error {
					rescanCalls.Add(1)
					catalog.Update(server.CatalogSnapshot{
						Agents: []config.AgentSpec{{
							ID:       "claude",
							Protocol: config.ProtocolACP,
							Command:  "claude",
							Models:   []string{"claude-sonnet-4-5"},
						}},
						Providers: []config.ProviderSpec{{
							ID:      "ollama",
							BaseURL: "http://127.0.0.1:11434/v1",
							Models:  []string{"qwen2.5-coder:7b", "llama3.2:latest"},
						}},
					})
					return nil
				},
			})
		}
	})
	fx.pairDevice(t)

	doReq := func(method, path string, body io.Reader, idemKey string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://roam.tailnet.ts.net"+path, body)
		req.RemoteAddr = "100.64.0.2:44321"
		req.Host = "roam.tailnet.ts.net"
		if method != http.MethodGet {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://roam.tailnet.ts.net")
			req.Header.Set(server.IdempotencyKeyHeader, idemKey)
		}
		req.AddCookie(fx.cookie)
		rec := httptest.NewRecorder()
		fx.router.ServeHTTP(rec, req)
		return rec
	}

	rec := doReq(http.MethodPost, "/api/v1/capabilities/rescan", strings.NewReader(`{}`), "rescan-1")
	var rescanResp capabilitiesPayload
	if err := wantJSON(rec, http.StatusOK, &rescanResp); err != nil {
		t.Fatalf("POST /api/v1/capabilities/rescan: %v", err)
	}
	if rescanCalls.Load() != 1 {
		t.Fatalf("Rescan hook calls = %d, want 1", rescanCalls.Load())
	}
	if len(rescanResp.Agents) != 1 || rescanResp.Agents[0].ID != "claude" || !slices.Equal(rescanResp.Agents[0].Models, []string{"claude-sonnet-4-5"}) {
		t.Fatalf("rescan agents = %+v, want claude with [claude-sonnet-4-5]", rescanResp.Agents)
	}
	if len(rescanResp.Providers) != 1 || rescanResp.Providers[0].ID != "ollama" || !slices.Equal(rescanResp.Providers[0].Models, []string{"qwen2.5-coder:7b", "llama3.2:latest"}) {
		t.Fatalf("rescan providers = %+v, want ollama with [qwen2.5-coder:7b llama3.2:latest]", rescanResp.Providers)
	}

	// GET /api/v1/capabilities must immediately reflect the rescanned snapshot.
	getRec := doReq(http.MethodGet, "/api/v1/capabilities", nil, "")
	var capsResp capabilitiesPayload
	if err := wantJSON(getRec, http.StatusOK, &capsResp); err != nil {
		t.Fatalf("GET /api/v1/capabilities after rescan: %v", err)
	}
	if len(capsResp.Providers) != 1 || capsResp.Providers[0].ID != "ollama" || !slices.Equal(capsResp.Providers[0].Models, []string{"qwen2.5-coder:7b", "llama3.2:latest"}) {
		t.Fatalf("GET /api/v1/capabilities providers = %+v, want ollama", capsResp.Providers)
	}
}

func TestConnectProviderContract(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		catalog := server.NewLiveCatalog(server.CatalogSnapshot{})
		var gotReq server.ConnectProviderRequest
		var calls atomic.Int32

		fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
			cfg.MountAPI = func(r chi.Router) {
				server.MountHandlers(r, server.APIDeps{
					Store:   cfg.Store,
					Catalog: catalog,
					ConnectProvider: func(_ context.Context, req server.ConnectProviderRequest) (config.ProviderSpec, error) {
						calls.Add(1)
						gotReq = req
						spec := config.ProviderSpec{
							ID:            req.ID,
							BaseURL:       req.BaseURL,
							APIKeyEnv:     req.APIKeyEnv,
							SupportsAudio: req.SupportsAudio,
							Models:        []string{"deepseek-r1:8b", "qwen2.5-coder:7b"},
						}
						catalog.Update(server.CatalogSnapshot{
							Providers: []config.ProviderSpec{spec},
						})
						return spec, nil
					},
				})
			}
		})
		fx.pairDevice(t)

		body, err := json.Marshal(map[string]any{
			"id":             "local-vllm",
			"base_url":       "http://127.0.0.1:8000/v1",
			"api_key_env":    "VLLM_API_KEY",
			"supports_audio": true,
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/providers", bytes.NewReader(body))
		req.RemoteAddr = "100.64.0.2:44321"
		req.Host = "roam.tailnet.ts.net"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://roam.tailnet.ts.net")
		req.Header.Set(server.IdempotencyKeyHeader, "connect-ok-1")
		req.AddCookie(fx.cookie)

		rec := httptest.NewRecorder()
		fx.router.ServeHTTP(rec, req)

		var out connectProviderResponsePayload
		if err := wantJSON(rec, http.StatusOK, &out); err != nil {
			t.Fatalf("POST /api/v1/providers: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("ConnectProvider calls = %d, want 1", calls.Load())
		}
		if gotReq.ID != "local-vllm" || gotReq.BaseURL != "http://127.0.0.1:8000/v1" || gotReq.APIKeyEnv != "VLLM_API_KEY" || !gotReq.SupportsAudio {
			t.Fatalf("ConnectProvider received %+v, want {ID:local-vllm BaseURL:http://127.0.0.1:8000/v1 APIKeyEnv:VLLM_API_KEY SupportsAudio:true}", gotReq)
		}
		if out.Provider.ID != "local-vllm" || out.Provider.BaseURL != "http://127.0.0.1:8000/v1" || !slices.Equal(out.Provider.Models, []string{"deepseek-r1:8b", "qwen2.5-coder:7b"}) {
			t.Fatalf("response provider = %+v, want local-vllm with discovered models", out.Provider)
		}
		if len(out.Capabilities.Providers) != 1 || out.Capabilities.Providers[0].ID != "local-vllm" {
			t.Fatalf("response capabilities.providers = %+v, want [local-vllm]", out.Capabilities.Providers)
		}
	})

	t.Run("validation_rejections", func(t *testing.T) {
		var calls atomic.Int32
		fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
			cfg.MountAPI = func(r chi.Router) {
				server.MountHandlers(r, server.APIDeps{
					Store:   cfg.Store,
					Catalog: server.NewLiveCatalog(server.CatalogSnapshot{}),
					ConnectProvider: func(context.Context, server.ConnectProviderRequest) (config.ProviderSpec, error) {
						calls.Add(1)
						return config.ProviderSpec{}, nil
					},
				})
			}
		})
		fx.pairDevice(t)

		cases := []struct {
			name    string
			payload map[string]any
		}{
			{
				name:    "missing_id",
				payload: map[string]any{"id": "", "base_url": "http://127.0.0.1:8000/v1"},
			},
			{
				name:    "invalid_url_scheme",
				payload: map[string]any{"id": "bad-scheme", "base_url": "ftp://127.0.0.1:8000/v1"},
			},
			{
				name:    "url_with_userinfo",
				payload: map[string]any{"id": "userinfo", "base_url": "http://user:pass@127.0.0.1:8000/v1"},
			},
			{
				name:    "inline_secret_in_api_key_env",
				payload: map[string]any{"id": "inline-sk", "base_url": "http://127.0.0.1:8000/v1", "api_key_env": "sk-live-secret123456"},
			},
			{
				name:    "assignment_in_api_key_env",
				payload: map[string]any{"id": "assign-env", "base_url": "http://127.0.0.1:8000/v1", "api_key_env": "OPENAI_API_KEY=secret"},
			},
		}

		for i, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				raw, err := json.Marshal(tc.payload)
				if err != nil {
					t.Fatalf("marshal payload: %v", err)
				}
				req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/providers", bytes.NewReader(raw))
				req.RemoteAddr = "100.64.0.2:44321"
				req.Host = "roam.tailnet.ts.net"
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Origin", "https://roam.tailnet.ts.net")
				req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("connect-invalid-%d", i))
				req.AddCookie(fx.cookie)

				rec := httptest.NewRecorder()
				fx.router.ServeHTTP(rec, req)
				decodeProblemResponse(t, rec, http.StatusBadRequest, "VALIDATION_ERROR")
			})
		}

		if calls.Load() != 0 {
			t.Fatalf("ConnectProvider called %d times on invalid requests, want 0", calls.Load())
		}
	})

	t.Run("provider_unreachable_and_zero_models", func(t *testing.T) {
		cases := []struct {
			name   string
			errMsg string
		}{
			{name: "unreachable", errMsg: "could not reach provider at http://127.0.0.1:9999/v1/models"},
			{name: "zero_models", errMsg: "provider at http://127.0.0.1:8000/v1/models returned no models"},
		}

		for i, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
					cfg.MountAPI = func(r chi.Router) {
						server.MountHandlers(r, server.APIDeps{
							Store:   cfg.Store,
							Catalog: server.NewLiveCatalog(server.CatalogSnapshot{}),
							ConnectProvider: func(context.Context, server.ConnectProviderRequest) (config.ProviderSpec, error) {
								return config.ProviderSpec{}, fmt.Errorf("%w: %s", server.ErrProviderUnreachable, tc.errMsg)
							},
						})
					}
				})
				fx.pairDevice(t)

				req := httptest.NewRequest(http.MethodPost, "https://roam.tailnet.ts.net/api/v1/providers", strings.NewReader(`{"id":"down","base_url":"http://127.0.0.1:9999/v1"}`))
				req.RemoteAddr = "100.64.0.2:44321"
				req.Host = "roam.tailnet.ts.net"
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Origin", "https://roam.tailnet.ts.net")
				req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("connect-502-%d", i))
				req.AddCookie(fx.cookie)

				rec := httptest.NewRecorder()
				fx.router.ServeHTTP(rec, req)
				prob := decodeProblemResponse(t, rec, http.StatusBadGateway, "PROVIDER_UNREACHABLE")
				if !strings.Contains(prob.Detail, tc.errMsg) {
					t.Fatalf("problem.detail = %q, want substring %q", prob.Detail, tc.errMsg)
				}
			})
		}
	})
}
