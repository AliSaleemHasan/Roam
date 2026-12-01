package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/webui"
)

func readHTTPResponseBody(t *testing.T, resp *http.Response, target string) []byte {
	t.Helper()
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader(%s): %v", target, err)
		}
		defer gz.Close()
		reader = gz
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read %s body: %v", target, err)
	}
	return body
}

func assertEmbeddedPWAGuidedConnectUI(t *testing.T, client *http.Client, origin string) {
	t.Helper()

	if webui.Dist == nil {
		t.Log("webui.Dist is nil (built without -tags embedweb); skipping embedded PWA asset checks")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rootURL := origin + "/"
	htmlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rootURL, nil)
	if err != nil {
		t.Fatalf("new GET %s request: %v", rootURL, err)
	}
	htmlResp, err := client.Do(htmlReq)
	if err != nil {
		t.Fatalf("GET %s: %v", rootURL, err)
	}
	htmlBody := readHTTPResponseBody(t, htmlResp, rootURL)
	htmlResp.Body.Close()
	if htmlResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200\nbody: %s", rootURL, htmlResp.StatusCode, string(htmlBody))
	}

	match := scriptSrcPattern.FindSubmatch(htmlBody)
	if match == nil {
		t.Fatalf("GET %s HTML missing <script src=\"...js\"> asset reference:\n%s", rootURL, string(htmlBody))
	}
	assetRef, err := url.Parse(string(match[1]))
	if err != nil {
		t.Fatalf("parse script src %q: %v", string(match[1]), err)
	}
	rootParsed, err := url.Parse(rootURL)
	if err != nil {
		t.Fatalf("parse root URL %q: %v", rootURL, err)
	}
	assetURL := rootParsed.ResolveReference(assetRef).String()

	assetReq, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		t.Fatalf("new GET %s request: %v", assetURL, err)
	}
	assetResp, err := client.Do(assetReq)
	if err != nil {
		t.Fatalf("GET %s: %v", assetURL, err)
	}
	assetBody := readHTTPResponseBody(t, assetResp, assetURL)
	assetResp.Body.Close()
	if assetResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", assetURL, assetResp.StatusCode)
	}

	bundle := string(assetBody)
	for _, want := range []string{"Scan again", "/api/v1/capabilities/rescan"} {
		if !strings.Contains(bundle, want) {
			t.Fatalf("embedded JS bundle %s is stale: missing guided connect UI string %q (rebuild with make build-pwa)", assetURL, want)
		}
	}
}

func TestAutoDiscoveryE2E(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())

	initialOllamaModels := []string{"llama3.2:latest", "qwen2.5-coder:7b"}
	rescannedOllamaModels := []string{"llama3.2:latest", "qwen2.5-coder:7b", "deepseek-r1:8b"}
	var extraModelReady atomic.Bool

	fakeOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			if extraModelReady.Load() {
				fmt.Fprintf(w, `{"data":[{"id":%q},{"id":%q},{"id":%q}]}`,
					rescannedOllamaModels[0], rescannedOllamaModels[1], rescannedOllamaModels[2])
				return
			}
			fmt.Fprintf(w, `{"data":[{"id":%q},{"id":%q}]}`, initialOllamaModels[0], initialOllamaModels[1])
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ready\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeOllama.Close()

	const secondProviderKey = "roam-e2e-second-provider-secret"
	t.Setenv("ROAM_E2E_SECOND_PROVIDER_KEY", secondProviderKey)

	secondProviderModels := []string{"custom-coder:14b"}
	var secondProviderAuth atomic.Value
	fakeSecondProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			secondProviderAuth.Store(r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"id":%q}]}`, secondProviderModels[0])
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeSecondProvider.Close()

	stubLocalDiscoveryHTTP(t, fakeOllama.URL, "")

	cfgDir := t.TempDir()
	workspaceRoot := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(workspaceRoot); err == nil {
		workspaceRoot = resolved
	}
	projectDir := filepath.Join(workspaceRoot, "auto-discovery-demo")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("create project dir: %v", err)
	}
	cfgYAML := fmt.Sprintf("workspace_roots:\n  - %q\n", workspaceRoot)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	origin, client, _, _, stop := startAndPairUp(t, cfgDir)
	defer stop()

	// 1. Verify startup auto-discovery persisted providers.yaml (0o600) and populated GET /api/v1/capabilities.
	providersPath := filepath.Join(cfgDir, "providers.yaml")
	info, err := os.Stat(providersPath)
	if err != nil {
		t.Fatalf("expected providers.yaml to be created at %s: %v", providersPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("providers.yaml mode = %#o, want 0o600", perm)
	}

	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s): %v", cfgDir, err)
	}
	if len(bundle.Providers) != 1 || bundle.Providers[0].ID != "ollama" || !reflect.DeepEqual(bundle.Providers[0].Models, initialOllamaModels) {
		t.Fatalf("startup persisted providers = %+v, want ollama with %v", bundle.Providers, initialOllamaModels)
	}

	caps := fetchCapabilities(t, client, origin)
	if len(caps.Providers) != 1 || caps.Providers[0].ID != "ollama" || !reflect.DeepEqual(caps.Providers[0].Models, initialOllamaModels) {
		t.Fatalf("initial GET /api/v1/capabilities providers = %+v, want ollama with %v", caps.Providers, initialOllamaModels)
	}

	// 2. Verify embedded PWA bundle freshness when built with -tags embedweb.
	assertEmbeddedPWAGuidedConnectUI(t, client, origin)

	// 3. Connect a second fake provider via POST /api/v1/providers and verify persistence + live capabilities.
	secondBaseURL := fakeSecondProvider.URL + "/v1"
	connStatus, _, connBody := postAuthedJSON(t, client, origin, "/api/v1/providers", "e2e-connect-second", map[string]any{
		"id":          "second-llm",
		"base_url":    secondBaseURL,
		"api_key_env": "ROAM_E2E_SECOND_PROVIDER_KEY",
	})
	if connStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/providers status = %d, want 200 (body: %s)", connStatus, string(connBody))
	}
	if gotAuth, _ := secondProviderAuth.Load().(string); gotAuth != "Bearer "+secondProviderKey {
		t.Fatalf("second provider probe Authorization = %q, want %q", gotAuth, "Bearer "+secondProviderKey)
	}

	// 4. Expose a new model on Ollama and trigger POST /api/v1/capabilities/rescan; verify refresh preserves second-llm.
	extraModelReady.Store(true)
	rescanStatus, _, rescanBody := postAuthedJSON(t, client, origin, "/api/v1/capabilities/rescan", "e2e-rescan-1", map[string]any{})
	if rescanStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/capabilities/rescan status = %d, want 200 (body: %s)", rescanStatus, string(rescanBody))
	}

	var rescanned capabilitiesResponse
	if err := json.Unmarshal(rescanBody, &rescanned); err != nil {
		t.Fatalf("decode POST /api/v1/capabilities/rescan: %v (body: %s)", err, string(rescanBody))
	}
	rescanProviders := make(map[string][]string, len(rescanned.Providers))
	for _, p := range rescanned.Providers {
		rescanProviders[p.ID] = p.Models
	}
	if !reflect.DeepEqual(rescanProviders["ollama"], rescannedOllamaModels) {
		t.Fatalf("rescan ollama models = %v, want %v", rescanProviders["ollama"], rescannedOllamaModels)
	}
	if !reflect.DeepEqual(rescanProviders["second-llm"], secondProviderModels) {
		t.Fatalf("rescan second-llm models = %v, want %v", rescanProviders["second-llm"], secondProviderModels)
	}

	bundleAfterRescan, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s) after rescan: %v", cfgDir, err)
	}
	persistedAfterRescan := make(map[string][]string, len(bundleAfterRescan.Providers))
	for _, p := range bundleAfterRescan.Providers {
		persistedAfterRescan[p.ID] = p.Models
	}
	if !reflect.DeepEqual(persistedAfterRescan["ollama"], rescannedOllamaModels) {
		t.Fatalf("persisted ollama models after rescan = %v, want %v", persistedAfterRescan["ollama"], rescannedOllamaModels)
	}
	if !reflect.DeepEqual(persistedAfterRescan["second-llm"], secondProviderModels) {
		t.Fatalf("persisted second-llm models after rescan = %v, want %v", persistedAfterRescan["second-llm"], secondProviderModels)
	}

	// 5. Create a project and start a session against a discovered model.
	projStatus, _, projBody := postAuthedJSON(t, client, origin, "/api/v1/projects", "e2e-create-proj", map[string]any{
		"name":     "auto-discovery-demo",
		"path":     projectDir,
		"init_git": false,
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
		t.Fatalf("decode POST /api/v1/projects response: %v (body: %s)", err, string(projBody))
	}
	if createdProj.Project.ID == "" {
		t.Fatalf("POST /api/v1/projects returned empty project id (body: %s)", string(projBody))
	}

	sessStatus, _, sessBody := postAuthedJSON(t, client, origin, "/api/v1/sessions", "e2e-create-sess", map[string]any{
		"project_id":     createdProj.Project.ID,
		"agent_id":       "second-llm",
		"model_id":       secondProviderModels[0],
		"use_worktree":   false,
		"initial_prompt": "hello from discovered model",
	})
	if sessStatus != http.StatusCreated {
		t.Fatalf("POST /api/v1/sessions status = %d, want 201 (body: %s)", sessStatus, string(sessBody))
	}
	var createdSess struct {
		Session struct {
			ID      string `json:"id"`
			AgentID string `json:"agent_id"`
			ModelID string `json:"model_id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(sessBody, &createdSess); err != nil {
		t.Fatalf("decode POST /api/v1/sessions response: %v (body: %s)", err, string(sessBody))
	}
	if createdSess.Session.ID == "" {
		t.Fatalf("POST /api/v1/sessions returned empty session id (body: %s)", string(sessBody))
	}
	if createdSess.Session.AgentID != "second-llm" || createdSess.Session.ModelID != secondProviderModels[0] {
		t.Fatalf("created session = %+v, want agent_id=second-llm model_id=%s", createdSess.Session, secondProviderModels[0])
	}
}
