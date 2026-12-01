package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
)

func postAuthedJSON(t *testing.T, client *http.Client, origin, path, idemKey string, payload any) (int, string, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s payload: %v", path, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new POST %s request: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.Header.Set(server.IdempotencyKeyHeader, idemKey)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	body, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read POST %s response: %v", path, readErr)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body
}

func TestUpConnectProviderPersistsReloadsAndValidates(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())
	stubLocalDiscoveryHTTP(t, "", "")

	const testAPIKey = "test-live-provider-key-068"
	t.Setenv("ROAM_TEST_CONNECT_KEY", testAPIKey)

	wantModels := []string{"qwen2.5-coder:7b", "llama3.2:latest"}
	var gotAuthHeader atomic.Value
	fakeProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			gotAuthHeader.Store(r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"id":%q},{"id":%q}]}`, wantModels[0], wantModels[1])
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeProvider.Close()

	emptyModelsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer emptyModelsServer.Close()

	closedServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closedServer.URL
	closedServer.Close()

	cfgDir := t.TempDir()
	workspaceRoot := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(workspaceRoot); err == nil {
		workspaceRoot = resolved
	}
	projectDir := filepath.Join(workspaceRoot, "demo-app")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("create project dir: %v", err)
	}
	cfgYAML := fmt.Sprintf("workspace_roots:\n  - %q\n", workspaceRoot)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	origin, client, _, _, stop := startAndPairUp(t, cfgDir)
	defer stop()

	// 1. Valid POST /api/v1/providers probes /models, persists providers.yaml (0o600),
	// updates LiveCatalog and SessionEngine, and returns { provider, capabilities }.
	baseURL := fakeProvider.URL + "/v1"
	status, _, body := postAuthedJSON(t, client, origin, "/api/v1/providers", "up-connect-ok", map[string]any{
		"id":             "custom-llm",
		"base_url":       baseURL,
		"api_key_env":    "ROAM_TEST_CONNECT_KEY",
		"supports_audio": true,
	})
	if status != http.StatusOK {
		t.Fatalf("POST /api/v1/providers status = %d, want 200 (body: %s)", status, string(body))
	}
	if authHdr, _ := gotAuthHeader.Load().(string); authHdr != "Bearer "+testAPIKey {
		t.Fatalf("probe Authorization header = %q, want %q", authHdr, "Bearer "+testAPIKey)
	}

	var connectResp struct {
		Provider struct {
			ID      string   `json:"id"`
			BaseURL string   `json:"base_url"`
			Models  []string `json:"models"`
		} `json:"provider"`
		Capabilities capabilitiesResponse `json:"capabilities"`
	}
	if err := json.Unmarshal(body, &connectResp); err != nil {
		t.Fatalf("decode POST /api/v1/providers response: %v (body: %s)", err, string(body))
	}
	if connectResp.Provider.ID != "custom-llm" || connectResp.Provider.BaseURL != baseURL || !reflect.DeepEqual(connectResp.Provider.Models, wantModels) {
		t.Fatalf("connectResp.Provider = %+v, want id=custom-llm base_url=%s models=%v", connectResp.Provider, baseURL, wantModels)
	}

	providersPath := filepath.Join(cfgDir, "providers.yaml")
	info, err := os.Stat(providersPath)
	if err != nil {
		t.Fatalf("expected providers.yaml to exist at %s: %v", providersPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("providers.yaml mode = %#o, want 0o600", perm)
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s): %v", cfgDir, err)
	}
	if len(bundle.Providers) != 1 || bundle.Providers[0].ID != "custom-llm" || !bundle.Providers[0].SupportsAudio || !reflect.DeepEqual(bundle.Providers[0].Models, wantModels) {
		t.Fatalf("persisted providers = %+v, want custom-llm with supports_audio=true and models %v", bundle.Providers, wantModels)
	}

	// Verify LiveCatalog was updated immediately.
	caps := fetchCapabilities(t, client, origin)
	foundInCaps := false
	for _, p := range caps.Providers {
		if p.ID == "custom-llm" && reflect.DeepEqual(p.Models, wantModels) {
			foundInCaps = true
		}
	}
	if !foundInCaps {
		t.Fatalf("GET /api/v1/capabilities providers = %+v, want custom-llm with %v", caps.Providers, wantModels)
	}

	// Verify SessionEngine was reloaded with the newly connected provider by creating a project and session.
	projStatus, _, projBody := postAuthedJSON(t, client, origin, "/api/v1/projects", "up-connect-proj", map[string]any{
		"name": "demo-app",
		"path": projectDir,
	})
	if projStatus != http.StatusCreated {
		t.Fatalf("POST /api/v1/projects status = %d, want 201 (body: %s)", projStatus, string(projBody))
	}
	var createdProj struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	if err := json.Unmarshal(projBody, &createdProj); err != nil {
		t.Fatalf("decode project response: %v", err)
	}

	sessStatus, _, sessBody := postAuthedJSON(t, client, origin, "/api/v1/sessions", "up-connect-sess", map[string]any{
		"project_id":     createdProj.Project.ID,
		"agent_id":       "custom-llm",
		"model_id":       wantModels[0],
		"use_worktree":   false,
		"initial_prompt": "hello from connected provider",
	})
	if sessStatus != http.StatusCreated {
		t.Fatalf("POST /api/v1/sessions with newly connected provider status = %d, want 201 (body: %s)", sessStatus, string(sessBody))
	}

	// 2. Invalid URL / inline secret must return 400 problem+json.
	invalidCases := []struct {
		name    string
		payload map[string]any
	}{
		{
			name:    "invalid_url",
			payload: map[string]any{"id": "bad-url", "base_url": "ftp://127.0.0.1:8000/v1"},
		},
		{
			name:    "inline_secret",
			payload: map[string]any{"id": "bad-secret", "base_url": baseURL, "api_key_env": "sk-proj-secret123456"},
		},
	}
	for i, tc := range invalidCases {
		st, ct, b := postAuthedJSON(t, client, origin, "/api/v1/providers", fmt.Sprintf("up-connect-400-%d", i), tc.payload)
		if st != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400 (body: %s)", tc.name, st, string(b))
		}
		if !strings.HasPrefix(ct, server.ProblemContentType) {
			t.Fatalf("%s: Content-Type = %q, want %q", tc.name, ct, server.ProblemContentType)
		}
	}

	// 3. Unreachable server and empty /models must return 502 PROVIDER_UNREACHABLE with plain-English detail.
	unreachableCases := []struct {
		name    string
		baseURL string
	}{
		{name: "unreachable_server", baseURL: closedURL + "/v1"},
		{name: "empty_models", baseURL: emptyModelsServer.URL + "/v1"},
	}
	for i, tc := range unreachableCases {
		st, ct, b := postAuthedJSON(t, client, origin, "/api/v1/providers", fmt.Sprintf("up-connect-502-%d", i), map[string]any{
			"id":       tc.name,
			"base_url": tc.baseURL,
		})
		if st != http.StatusBadGateway {
			t.Fatalf("%s: status = %d, want 502 (body: %s)", tc.name, st, string(b))
		}
		if !strings.HasPrefix(ct, server.ProblemContentType) {
			t.Fatalf("%s: Content-Type = %q, want %q", tc.name, ct, server.ProblemContentType)
		}
		var prob server.Problem
		if err := json.Unmarshal(b, &prob); err != nil {
			t.Fatalf("%s: decode problem+json: %v (body: %s)", tc.name, err, string(b))
		}
		if prob.Code != "PROVIDER_UNREACHABLE" || strings.TrimSpace(prob.Detail) == "" {
			t.Fatalf("%s: problem = %+v, want code PROVIDER_UNREACHABLE with non-empty detail", tc.name, prob)
		}
	}
}

func TestUpRescanCapabilitiesDiscoversPersistsAndUpdatesLiveCatalog(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())

	wantModels := []string{"qwen2.5-coder:7b", "llama3.2:latest"}
	var ollamaReady atomic.Bool
	fakeOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ollamaReady.Load() {
			http.Error(w, "starting up", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"id":%q},{"id":%q}]}`, wantModels[0], wantModels[1])
	}))
	defer fakeOllama.Close()

	stubLocalDiscoveryHTTP(t, fakeOllama.URL, "")

	cfgDir := t.TempDir()
	origin, client, _, _, stop := startAndPairUp(t, cfgDir)
	defer stop()

	// Before Ollama starts, capabilities should have no providers.
	before := fetchCapabilities(t, client, origin)
	if len(before.Providers) != 0 {
		t.Fatalf("initial providers = %+v, want empty before ollama starts", before.Providers)
	}

	// Bring Ollama online, then trigger POST /api/v1/capabilities/rescan.
	ollamaReady.Store(true)

	status, _, body := postAuthedJSON(t, client, origin, "/api/v1/capabilities/rescan", "up-rescan-1", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("POST /api/v1/capabilities/rescan status = %d, want 200 (body: %s)", status, string(body))
	}

	var rescanned capabilitiesResponse
	if err := json.Unmarshal(body, &rescanned); err != nil {
		t.Fatalf("decode POST /api/v1/capabilities/rescan: %v (body: %s)", err, string(body))
	}
	foundRescan := false
	for _, p := range rescanned.Providers {
		if p.ID == "ollama" && reflect.DeepEqual(p.Models, wantModels) {
			foundRescan = true
		}
	}
	if !foundRescan {
		t.Fatalf("rescan response providers = %+v, want ollama with %v", rescanned.Providers, wantModels)
	}

	// GET /api/v1/capabilities must immediately reflect the rescanned provider.
	after := fetchCapabilities(t, client, origin)
	foundAfter := false
	for _, p := range after.Providers {
		if p.ID == "ollama" && reflect.DeepEqual(p.Models, wantModels) {
			foundAfter = true
		}
	}
	if !foundAfter {
		t.Fatalf("GET /api/v1/capabilities after rescan providers = %+v, want ollama with %v", after.Providers, wantModels)
	}

	// providers.yaml must be persisted with mode 0o600 and load cleanly.
	providersPath := filepath.Join(cfgDir, "providers.yaml")
	info, err := os.Stat(providersPath)
	if err != nil {
		t.Fatalf("expected providers.yaml after rescan at %s: %v", providersPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("providers.yaml mode = %#o, want 0o600", perm)
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s): %v", cfgDir, err)
	}
	if len(bundle.Providers) != 1 || bundle.Providers[0].ID != "ollama" || !reflect.DeepEqual(bundle.Providers[0].Models, wantModels) {
		t.Fatalf("persisted providers after rescan = %+v, want ollama with %v", bundle.Providers, wantModels)
	}
}
