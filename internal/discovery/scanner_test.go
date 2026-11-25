package discovery_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

func createGitRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("create git dir %q: %v", dir, err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolve repo path %q: %v", dir, err)
	}
	return filepath.Clean(resolved)
}

func newModelsServer(t *testing.T, models []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		type modelEntry struct {
			ID string `json:"id"`
		}
		resp := struct {
			Data []modelEntry `json:"data"`
		}{
			Data: make([]modelEntry, 0, len(models)),
		}
		for _, id := range models {
			resp.Data = append(resp.Data, modelEntry{ID: id})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode models response: %v", err)
		}
	}))
}

func TestScannerDiscoversAgentsProvidersForgesAndBoundedRepos(t *testing.T) {
	knownAgents := []string{
		"claude",
		"codex",
		"gemini",
		"agy",
		"grok",
		"t3code",
		"aider",
		"opencode",
		"goose",
	}

	fakeBins := make(map[string]string, len(knownAgents)+3)
	for _, name := range knownAgents {
		fakeBins[name] = "/fake/bin/" + name
	}
	fakeBins["gh"] = "/fake/bin/gh"
	fakeBins["glab"] = "/fake/bin/glab"
	fakeBins["tea"] = "/fake/bin/tea"

	ollamaSrv := newModelsServer(t, []string{"qwen2.5-coder:32b", "llama3.2:latest"})
	defer ollamaSrv.Close()

	lmStudioSrv := newModelsServer(t, []string{"deepseek-r1-distill-qwen-14b"})
	defer lmStudioSrv.Close()

	forgeAuth := map[string]bool{
		"gh":   true,
		"glab": false,
		"tea":  true,
	}

	workspaceRoot := t.TempDir()
	outsideRoot := t.TempDir()

	depth1Repo := createGitRepo(t, filepath.Join(workspaceRoot, "repo-d1"))
	depth2Repo := createGitRepo(t, filepath.Join(workspaceRoot, "org", "repo-d2"))
	depth3Repo := createGitRepo(t, filepath.Join(workspaceRoot, "org", "team", "repo-d3"))
	depth4Repo := createGitRepo(t, filepath.Join(workspaceRoot, "a", "b", "c", "repo-d4"))
	outsideRepo := createGitRepo(t, filepath.Join(outsideRoot, "secret-repo"))

	if err := os.Symlink(outsideRepo, filepath.Join(workspaceRoot, "escape-repo")); err != nil {
		t.Fatalf("create symlink to outside repo: %v", err)
	}
	if err := os.Symlink(outsideRoot, filepath.Join(workspaceRoot, "escape-dir")); err != nil {
		t.Fatalf("create symlink to outside dir: %v", err)
	}

	scanner := discovery.NewScanner(discovery.Options{
		LookPath: func(file string) (string, error) {
			if p, ok := fakeBins[file]; ok {
				return p, nil
			}
			return "", exec.ErrNotFound
		},
		OllamaBaseURL:   ollamaSrv.URL + "/v1",
		LMStudioBaseURL: lmStudioSrv.URL + "/v1",
		ForgeAuthChecker: func(_ context.Context, cli string) (bool, error) {
			return forgeAuth[cli], nil
		},
		MaxRepoDepth: 3,
	})

	got, err := scanner.Scan(context.Background(), []string{workspaceRoot})
	if err != nil {
		t.Fatalf("Scan() unexpected error: %v", err)
	}

	agentsByID := make(map[string]config.AgentSpec, len(got.Agents))
	for _, a := range got.Agents {
		agentsByID[a.ID] = a
	}
	if len(agentsByID) != len(knownAgents) {
		t.Fatalf("discovered %d agents, want %d: %+v", len(agentsByID), len(knownAgents), got.Agents)
	}
	for _, id := range knownAgents {
		spec, ok := agentsByID[id]
		if !ok {
			t.Errorf("missing expected discovered agent %q", id)
			continue
		}
		if !spec.Protocol.Valid() {
			t.Errorf("agent %q has invalid protocol %q", id, spec.Protocol)
		}
		if spec.Command == "" {
			t.Errorf("agent %q has empty command", id)
		}
	}

	providersByID := make(map[string]config.ProviderSpec, len(got.Providers))
	for _, p := range got.Providers {
		providersByID[p.ID] = p
	}
	ollamaSpec, ok := providersByID["ollama"]
	if !ok {
		t.Fatalf("missing discovered ollama provider in %+v", got.Providers)
	}
	if ollamaSpec.BaseURL != ollamaSrv.URL+"/v1" {
		t.Errorf("ollama BaseURL = %q, want %q", ollamaSpec.BaseURL, ollamaSrv.URL+"/v1")
	}
	if !reflect.DeepEqual(ollamaSpec.Models, []string{"qwen2.5-coder:32b", "llama3.2:latest"}) {
		t.Errorf("ollama Models = %v, want [qwen2.5-coder:32b llama3.2:latest]", ollamaSpec.Models)
	}

	lmSpec, ok := providersByID["lmstudio"]
	if !ok {
		t.Fatalf("missing discovered lmstudio provider in %+v", got.Providers)
	}
	if lmSpec.BaseURL != lmStudioSrv.URL+"/v1" {
		t.Errorf("lmstudio BaseURL = %q, want %q", lmSpec.BaseURL, lmStudioSrv.URL+"/v1")
	}
	if !reflect.DeepEqual(lmSpec.Models, []string{"deepseek-r1-distill-qwen-14b"}) {
		t.Errorf("lmstudio Models = %v, want [deepseek-r1-distill-qwen-14b]", lmSpec.Models)
	}

	forgesByName := make(map[string]discovery.ForgeStatus, len(got.Forges))
	for _, f := range got.Forges {
		forgesByName[f.Name] = f
	}
	for cli, wantAuth := range forgeAuth {
		status, ok := forgesByName[cli]
		if !ok {
			t.Errorf("missing forge status for %q in %+v", cli, got.Forges)
			continue
		}
		if status.Authenticated != wantAuth {
			t.Errorf("forge %q Authenticated = %v, want %v", cli, status.Authenticated, wantAuth)
		}
	}

	repoPaths := make(map[string]struct{}, len(got.Repos))
	for _, r := range got.Repos {
		resolved, err := filepath.EvalSymlinks(r.Path)
		if err != nil {
			t.Fatalf("resolve discovered repo %q: %v", r.Path, err)
		}
		repoPaths[filepath.Clean(resolved)] = struct{}{}
	}

	for _, want := range []string{depth1Repo, depth2Repo, depth3Repo} {
		if _, ok := repoPaths[want]; !ok {
			t.Errorf("expected repo %q to be discovered; got %+v", want, got.Repos)
		}
	}
	for _, forbidden := range []string{depth4Repo, outsideRepo} {
		if _, ok := repoPaths[forbidden]; ok {
			t.Errorf("repo %q must not be discovered (depth limit or symlink escape); got %+v", forbidden, got.Repos)
		}
	}
}

func TestScannerCompletesUnderOneSecondWhenLocalProvidersUnreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate closed port: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slowSrv.Close()

	scanner := discovery.NewScanner(discovery.Options{
		LookPath: func(string) (string, error) {
			return "", exec.ErrNotFound
		},
		OllamaBaseURL:   "http://" + closedAddr + "/v1",
		LMStudioBaseURL: slowSrv.URL + "/v1",
		ForgeAuthChecker: func(context.Context, string) (bool, error) {
			return false, nil
		},
	})

	start := time.Now()
	got, err := scanner.Scan(context.Background(), []string{t.TempDir()})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Scan() unexpected error with unreachable providers: %v", err)
	}
	if elapsed >= time.Second {
		t.Fatalf("Scan() took %v, want < 1s even when local provider ports are closed or unresponsive", elapsed)
	}
	if len(got.Providers) != 0 {
		t.Fatalf("expected no discovered providers when ports are unreachable, got %+v", got.Providers)
	}
}

func TestMergeBundlePreservesUserOverridesWithoutOverwriting(t *testing.T) {
	cfgDir := t.TempDir()
	writeFile := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	writeFile("config.yaml", `
workspace_roots:
  - /home/dev/code
defaults:
  agent_id: claude
  provider_id: ollama
  model_id: custom-pinned-model
`)
	writeFile("agents.yaml", `
agents:
  - id: claude
    protocol: pty
    command: /custom/bin/claude
    args:
      - --custom-flag
    env_allowlist:
      - ANTHROPIC_API_KEY
  - id: my-custom-agent
    protocol: pty
    command: /usr/local/bin/my-agent
`)
	writeFile("providers.yaml", `
providers:
  - id: ollama
    base_url: http://10.0.0.5:11434/v1
    models:
      - custom-pinned-model
    supports_audio: true
  - id: openai
    base_url: https://api.openai.com/v1
    api_key_env: OPENAI_API_KEY
    models:
      - gpt-4.1
`)

	userBundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir() unexpected error: %v", err)
	}
	origAgentCount := len(userBundle.Agents)
	origProviderCount := len(userBundle.Providers)

	discovered := discovery.Result{
		Agents: []config.AgentSpec{
			{
				ID:       "claude",
				Protocol: config.ProtocolACP,
				Command:  "/usr/bin/claude",
				Args:     []string{"--acp"},
			},
			{
				ID:       "codex",
				Protocol: config.ProtocolACP,
				Command:  "/usr/bin/codex",
			},
			{
				ID:       "aider",
				Protocol: config.ProtocolPTY,
				Command:  "/usr/bin/aider",
			},
		},
		Providers: []config.ProviderSpec{
			{
				ID:      "ollama",
				BaseURL: "http://localhost:11434/v1",
				Models:  []string{"qwen2.5-coder:32b"},
			},
			{
				ID:      "lmstudio",
				BaseURL: "http://localhost:1234/v1",
				Models:  []string{"deepseek-r1-distill-qwen-14b"},
			},
		},
	}

	merged := discovery.MergeBundle(userBundle, discovered)

	if !reflect.DeepEqual(merged.Config, userBundle.Config) {
		t.Errorf("merged.Config = %+v, want user config %+v", merged.Config, userBundle.Config)
	}
	if len(userBundle.Agents) != origAgentCount || len(userBundle.Providers) != origProviderCount {
		t.Errorf("MergeBundle mutated input userBundle slices")
	}

	agentsByID := make(map[string]config.AgentSpec, len(merged.Agents))
	for _, a := range merged.Agents {
		if _, dup := agentsByID[a.ID]; dup {
			t.Errorf("duplicate agent id %q in merged bundle", a.ID)
		}
		agentsByID[a.ID] = a
	}
	wantClaude := config.AgentSpec{
		ID:           "claude",
		Protocol:     config.ProtocolPTY,
		Command:      "/custom/bin/claude",
		Args:         []string{"--custom-flag"},
		EnvAllowlist: []string{"ANTHROPIC_API_KEY"},
	}
	if !reflect.DeepEqual(agentsByID["claude"], wantClaude) {
		t.Errorf("user claude override was overwritten:\ngot:  %+v\nwant: %+v", agentsByID["claude"], wantClaude)
	}
	for _, expectedID := range []string{"my-custom-agent", "codex", "aider"} {
		if _, ok := agentsByID[expectedID]; !ok {
			t.Errorf("missing expected agent %q in merged bundle", expectedID)
		}
	}

	providersByID := make(map[string]config.ProviderSpec, len(merged.Providers))
	for _, p := range merged.Providers {
		if _, dup := providersByID[p.ID]; dup {
			t.Errorf("duplicate provider id %q in merged bundle", p.ID)
		}
		providersByID[p.ID] = p
	}
	wantOllama := config.ProviderSpec{
		ID:            "ollama",
		BaseURL:       "http://10.0.0.5:11434/v1",
		Models:        []string{"custom-pinned-model"},
		SupportsAudio: true,
	}
	if !reflect.DeepEqual(providersByID["ollama"], wantOllama) {
		t.Errorf("user ollama override was overwritten:\ngot:  %+v\nwant: %+v", providersByID["ollama"], wantOllama)
	}
	for _, expectedID := range []string{"openai", "lmstudio"} {
		if _, ok := providersByID[expectedID]; !ok {
			t.Errorf("missing expected provider %q in merged bundle", expectedID)
		}
	}
}
