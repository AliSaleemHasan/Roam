package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"gopkg.in/yaml.v3"
)

type localProbeRewriteTransport struct {
	base            http.RoundTripper
	ollamaTargetURL *url.URL
	lmStudioURL     *url.URL
}

func (t *localProbeRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.URL.Host {
	case "localhost:11434", "127.0.0.1:11434":
		if t.ollamaTargetURL == nil {
			return nil, errors.New("connection refused (test stub: ollama unreachable)")
		}
		cloned := req.Clone(req.Context())
		cloned.URL.Scheme = t.ollamaTargetURL.Scheme
		cloned.URL.Host = t.ollamaTargetURL.Host
		cloned.Host = t.ollamaTargetURL.Host
		return t.base.RoundTrip(cloned)
	case "localhost:1234", "127.0.0.1:1234":
		if t.lmStudioURL == nil {
			return nil, errors.New("connection refused (test stub: lmstudio unreachable)")
		}
		cloned := req.Clone(req.Context())
		cloned.URL.Scheme = t.lmStudioURL.Scheme
		cloned.URL.Host = t.lmStudioURL.Host
		cloned.Host = t.lmStudioURL.Host
		return t.base.RoundTrip(cloned)
	default:
		return t.base.RoundTrip(req)
	}
}

func stubLocalDiscoveryHTTP(t *testing.T, ollamaURL, lmStudioURL string) {
	t.Helper()
	orig := http.DefaultTransport
	if orig == nil {
		orig = &http.Transport{}
	}
	rt := &localProbeRewriteTransport{base: orig}
	if ollamaURL != "" {
		parsed, err := url.Parse(ollamaURL)
		if err != nil {
			t.Fatalf("parse ollama stub URL %q: %v", ollamaURL, err)
		}
		rt.ollamaTargetURL = parsed
	}
	if lmStudioURL != "" {
		parsed, err := url.Parse(lmStudioURL)
		if err != nil {
			t.Fatalf("parse lmstudio stub URL %q: %v", lmStudioURL, err)
		}
		rt.lmStudioURL = parsed
	}
	http.DefaultTransport = rt
	t.Cleanup(func() {
		http.DefaultTransport = orig
	})
}

func writeFakeACPBinary(t *testing.T, dir, name string, models []string) string {
	t.Helper()
	type modelEntry struct {
		ModelID string `json:"modelId"`
		Name    string `json:"name"`
	}
	entries := make([]modelEntry, 0, len(models))
	for _, m := range models {
		entries = append(entries, modelEntry{ModelID: m, Name: m})
	}
	sessionResp, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"result": map[string]any{
			"sessionId": "probe-session-1",
			"models": map[string]any{
				"currentModelId":  models[0],
				"availableModels": entries,
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal fake ACP session/new response: %v", err)
	}

	script := fmt.Sprintf(`#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      printf '%%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}'
      ;;
    *'"method":"session/new"'*)
      printf '%%s\n' '%s'
      exit 0
      ;;
  esac
done
`, strings.ReplaceAll(string(sessionResp), "'", "'\\''"))

	binPath := filepath.Join(dir, name)
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ACP binary %q: %v", binPath, err)
	}
	return binPath
}

type capabilitiesResponse struct {
	Agents []struct {
		ID       string          `json:"id"`
		Protocol config.Protocol `json:"protocol"`
		Command  string          `json:"command"`
		Models   []string        `json:"models"`
	} `json:"agents"`
	Providers []struct {
		ID      string   `json:"id"`
		BaseURL string   `json:"base_url"`
		Models  []string `json:"models"`
	} `json:"providers"`
}

func startAndPairUp(t *testing.T, cfgDir string) (origin string, client *http.Client, stdout, stderr *safeBuf, stop func()) {
	t.Helper()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 10*time.Second)
	runCtx, cancelRun := context.WithCancel(deadline)

	stdout = &safeBuf{}
	stderr = &safeBuf{}
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveUp(runCtx, upOptions{
			lan:       true,
			addr:      "127.0.0.1:0",
			owner:     testOwnerLogin,
			configDir: cfgDir,
		}, stdout, stderr)
	}()

	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			cancelRun()
			select {
			case <-serveDone:
			case <-time.After(3 * time.Second):
			}
			stopDeadline()
		})
	}
	t.Cleanup(stop)

	pairURL := waitForPairURL(t, deadline, stdout, stderr, serveDone)
	parsed, err := url.Parse(pairURL)
	if err != nil {
		t.Fatalf("parse printed pair URL %q: %v", pairURL, err)
	}
	origin = parsed.Scheme + "://" + parsed.Host
	token := strings.TrimPrefix(parsed.Path, "/pair/")
	if parsed.Scheme == "" || parsed.Host == "" || token == "" || token == parsed.Path {
		t.Fatalf("printed pair URL %q missing scheme/host/token", pairURL)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client = &http.Client{
		Jar:       jar,
		Timeout:   3 * time.Second,
		Transport: &http.Transport{},
	}

	waitForHealthz(t, deadline, client, origin, stderr, serveDone)

	pairStatus, pairBody := postPair(t, deadline, client, origin, token, "DiscoveryTestPhone")
	if pairStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want 200 (body: %s)", pairStatus, pairBody)
	}
	return origin, client, stdout, stderr, stop
}

func fetchCapabilities(t *testing.T, client *http.Client, origin string) capabilitiesResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/v1/capabilities", nil)
	if err != nil {
		t.Fatalf("new GET /api/v1/capabilities request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/capabilities: %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read GET /api/v1/capabilities body: %v", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/capabilities status = %d, want 200 (body: %s)", resp.StatusCode, string(body))
	}
	var caps capabilitiesResponse
	if err := json.Unmarshal(body, &caps); err != nil {
		t.Fatalf("decode GET /api/v1/capabilities JSON %q: %v", string(body), err)
	}
	return caps
}

func TestUpDiscoveryProviderWritesYAMLAndCapabilities(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())

	wantModels := []string{"llama3.2:latest", "qwen2.5-coder:7b"}
	fakeOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	origin, client, stdout, _, stop := startAndPairUp(t, cfgDir)
	defer stop()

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
	if len(bundle.Providers) != 1 || bundle.Providers[0].ID != "ollama" {
		t.Fatalf("persisted providers = %+v, want single provider with id \"ollama\"", bundle.Providers)
	}
	if !reflect.DeepEqual(bundle.Providers[0].Models, wantModels) {
		t.Fatalf("persisted ollama models = %v, want %v", bundle.Providers[0].Models, wantModels)
	}

	caps := fetchCapabilities(t, client, origin)
	var found bool
	for _, p := range caps.Providers {
		if p.ID == "ollama" {
			found = true
			if !reflect.DeepEqual(p.Models, wantModels) {
				t.Fatalf("GET /api/v1/capabilities ollama models = %v, want %v", p.Models, wantModels)
			}
		}
	}
	if !found {
		t.Fatalf("GET /api/v1/capabilities providers = %+v, want provider \"ollama\"", caps.Providers)
	}

	out := strings.ToLower(stdout.String())
	if !strings.Contains(out, "provider") || !strings.Contains(out, "model") || !strings.Contains(out, "1") || !strings.Contains(out, "2") {
		t.Fatalf("stdout missing concise startup summary with provider and model counts:\n%s", stdout.String())
	}
}

func TestUpDiscoveryACPAgentPersistsModelsAndPreservesManualEntries(t *testing.T) {
	isolateHome(t)
	stubLocalDiscoveryHTTP(t, "", "")

	wantModels := []string{"claude-sonnet-4-5", "claude-opus-4-1"}
	binDir := t.TempDir()
	writeFakeACPBinary(t, binDir, "claude", wantModels)
	t.Setenv("PATH", binDir)

	cfgDir := t.TempDir()

	// First startup against empty config dir discovers ACP agent and persists agents.yaml (0o600).
	origin1, client1, _, _, stop1 := startAndPairUp(t, cfgDir)

	agentsPath := filepath.Join(cfgDir, "agents.yaml")
	info, err := os.Stat(agentsPath)
	if err != nil {
		t.Fatalf("expected agents.yaml to be created at %s: %v", agentsPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("agents.yaml mode = %#o, want 0o600", perm)
	}

	bundle1, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s) after first run: %v", cfgDir, err)
	}
	if len(bundle1.Agents) != 1 || bundle1.Agents[0].ID != "claude" {
		t.Fatalf("first run persisted agents = %+v, want single agent \"claude\"", bundle1.Agents)
	}
	if !reflect.DeepEqual(bundle1.Agents[0].Models, wantModels) {
		t.Fatalf("first run claude models = %v, want %v", bundle1.Agents[0].Models, wantModels)
	}

	caps1 := fetchCapabilities(t, client1, origin1)
	foundClaude := false
	for _, a := range caps1.Agents {
		if a.ID == "claude" {
			foundClaude = true
			if !reflect.DeepEqual(a.Models, wantModels) {
				t.Fatalf("first run /api/v1/capabilities claude models = %v, want %v", a.Models, wantModels)
			}
		}
	}
	if !foundClaude {
		t.Fatalf("first run /api/v1/capabilities agents = %+v, want \"claude\"", caps1.Agents)
	}
	stop1()

	// Add manual agent entry, manual overrides on claude, and a secret-backed provider before restart.
	const agentSecret = "tok-roam-secret-do-not-leak-888"
	const providerSecret = "sk-roam-secret-do-not-leak-999"
	t.Setenv("ROAM_TEST_AGENT_TOKEN", agentSecret)
	t.Setenv("ROAM_TEST_PROVIDER_SECRET", providerSecret)

	manualAgents := config.AgentsFile{
		Agents: []config.AgentSpec{
			{
				ID:           "claude",
				Protocol:     config.ProtocolACP,
				Command:      bundle1.Agents[0].Command,
				Args:         []string{"--custom-flag"},
				EnvAllowlist: []string{"ROAM_TEST_AGENT_TOKEN"},
			},
			{
				ID:       "custom-pty",
				Protocol: config.ProtocolPTY,
				Command:  "/usr/bin/env",
			},
		},
	}
	agentsBytes, err := yaml.Marshal(manualAgents)
	if err != nil {
		t.Fatalf("marshal manual agents.yaml: %v", err)
	}
	if err := os.WriteFile(agentsPath, agentsBytes, 0o600); err != nil {
		t.Fatalf("write manual agents.yaml: %v", err)
	}

	manualProviders := config.ProvidersFile{
		Providers: []config.ProviderSpec{
			{
				ID:        "manual-openai",
				BaseURL:   "https://api.example.invalid/v1",
				APIKeyEnv: "ROAM_TEST_PROVIDER_SECRET",
				Models:    []string{"gpt-4.1-mini"},
			},
		},
	}
	providersBytes, err := yaml.Marshal(manualProviders)
	if err != nil {
		t.Fatalf("marshal manual providers.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "providers.yaml"), providersBytes, 0o600); err != nil {
		t.Fatalf("write manual providers.yaml: %v", err)
	}

	// Second startup must preserve manual entries/overrides while refreshing discovered ACP models,
	// and never leak secret values to stdout or stderr.
	origin2, client2, stdout2, stderr2, stop2 := startAndPairUp(t, cfgDir)
	defer stop2()

	bundle2, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s) after restart: %v", cfgDir, err)
	}
	agentsByID := make(map[string]config.AgentSpec, len(bundle2.Agents))
	for _, a := range bundle2.Agents {
		agentsByID[a.ID] = a
	}
	gotClaude, ok := agentsByID["claude"]
	if !ok {
		t.Fatalf("restart agents.yaml missing \"claude\": %+v", bundle2.Agents)
	}
	if !reflect.DeepEqual(gotClaude.Args, []string{"--custom-flag"}) {
		t.Fatalf("restart overwrote claude manual args = %v, want [--custom-flag]", gotClaude.Args)
	}
	if !reflect.DeepEqual(gotClaude.EnvAllowlist, []string{"ROAM_TEST_AGENT_TOKEN"}) {
		t.Fatalf("restart overwrote claude manual env_allowlist = %v, want [ROAM_TEST_AGENT_TOKEN]", gotClaude.EnvAllowlist)
	}
	if !reflect.DeepEqual(gotClaude.Models, wantModels) {
		t.Fatalf("restart claude models = %v, want %v", gotClaude.Models, wantModels)
	}
	gotCustom, ok := agentsByID["custom-pty"]
	if !ok || gotCustom.Protocol != config.ProtocolPTY || gotCustom.Command != "/usr/bin/env" {
		t.Fatalf("restart did not preserve manual agent \"custom-pty\": %+v", bundle2.Agents)
	}

	caps2 := fetchCapabilities(t, client2, origin2)
	capAgents := make(map[string][]string, len(caps2.Agents))
	for _, a := range caps2.Agents {
		capAgents[a.ID] = a.Models
	}
	if !reflect.DeepEqual(capAgents["claude"], wantModels) {
		t.Fatalf("restart /api/v1/capabilities claude models = %v, want %v", capAgents["claude"], wantModels)
	}
	if _, ok := capAgents["custom-pty"]; !ok {
		t.Fatalf("restart /api/v1/capabilities missing manual agent \"custom-pty\": %+v", caps2.Agents)
	}

	combinedOut := stdout2.String() + stderr2.String()
	if strings.Contains(combinedOut, agentSecret) || strings.Contains(combinedOut, providerSecret) {
		t.Fatalf("startup output leaked secret value:\nstdout:\n%s\nstderr:\n%s", stdout2.String(), stderr2.String())
	}
}

func TestUpDiscoveryEmptyHintAndWriteFailureResilience(t *testing.T) {
	t.Run("empty_detection_prints_hint", func(t *testing.T) {
		isolateHome(t)
		t.Setenv("PATH", t.TempDir())
		stubLocalDiscoveryHTTP(t, "", "")

		cfgDir := t.TempDir()
		_, _, stdout, _, stop := startAndPairUp(t, cfgDir)
		defer stop()

		if fileExists(filepath.Join(cfgDir, "agents.yaml")) {
			t.Fatal("expected agents.yaml not to be created when no agents are detected")
		}
		if fileExists(filepath.Join(cfgDir, "providers.yaml")) {
			t.Fatal("expected providers.yaml not to be created when no providers are detected")
		}

		out := strings.ToLower(stdout.String())
		if !strings.Contains(out, "agent") && !strings.Contains(out, "provider") {
			t.Fatalf("stdout missing actionable hint when no agents or providers are detected:\n%s", stdout.String())
		}
	})

	t.Run("yaml_write_failure_warns_and_keeps_running", func(t *testing.T) {
		isolateHome(t)
		t.Setenv("PATH", t.TempDir())

		cfgDir := t.TempDir()
		wantModels := []string{"llama3.2:latest"}

		var blockOnce sync.Once
		fakeOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/models" {
				http.NotFound(w, r)
				return
			}
			// Create a non-empty directory at providers.yaml after config.LoadDir has succeeded
			// so atomic rename fails during startup persistence while roam.db stays writable.
			blockOnce.Do(func() {
				dirPath := filepath.Join(cfgDir, "providers.yaml")
				_ = os.MkdirAll(dirPath, 0o700)
				_ = os.WriteFile(filepath.Join(dirPath, "blocker"), []byte("x"), 0o600)
			})
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"id":%q}]}`, wantModels[0])
		}))
		defer fakeOllama.Close()

		stubLocalDiscoveryHTTP(t, fakeOllama.URL, "")

		origin, client, _, stderr, stop := startAndPairUp(t, cfgDir)
		defer stop()

		caps := fetchCapabilities(t, client, origin)
		found := false
		for _, p := range caps.Providers {
			if p.ID == "ollama" {
				found = true
				if !reflect.DeepEqual(p.Models, wantModels) {
					t.Fatalf("GET /api/v1/capabilities ollama models = %v, want %v", p.Models, wantModels)
				}
			}
		}
		if !found {
			t.Fatalf("GET /api/v1/capabilities providers = %+v, want \"ollama\" even when persisting providers.yaml fails", caps.Providers)
		}

		errOut := strings.ToLower(stderr.String())
		if !strings.Contains(errOut, "providers.yaml") {
			t.Fatalf("stderr missing warning about failing to persist providers.yaml:\n%s", stderr.String())
		}
	})
}
