package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

// agentFromYAML fills AgentSpec from YAML so models round-trip once that field exists.
func agentFromYAML(t *testing.T, document string) config.AgentSpec {
	t.Helper()
	var spec config.AgentSpec
	if err := yaml.Unmarshal([]byte(document), &spec); err != nil {
		t.Fatalf("unmarshal agent yaml: %v", err)
	}
	return spec
}

func TestCapabilitiesAgentModels(t *testing.T) {
	newRouter := func(deps server.APIDeps) chi.Router {
		r := chi.NewRouter()
		r.Route("/api/v1", func(api chi.Router) {
			server.MountHandlers(api, deps)
		})
		return r
	}

	deps := server.APIDeps{
		Agents: []config.AgentSpec{
			agentFromYAML(t, `
id: claude
protocol: acp
command: claude
models:
  - claude-sonnet
  - claude-opus
`),
			{
				ID:       "ollama",
				Protocol: config.ProtocolACP,
				Command:  "ollama",
			},
			{
				ID:       "bare",
				Protocol: config.ProtocolPTY,
				Command:  "bare",
			},
		},
		Providers: []config.ProviderSpec{
			{
				ID:      "claude",
				BaseURL: "https://api.anthropic.com/v1",
				Models:  []string{"provider-sonnet"},
			},
			{
				ID:      "ollama",
				BaseURL: "http://127.0.0.1:11434/v1",
				Models:  []string{"llama3", "qwen"},
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
	rec := httptest.NewRecorder()
	newRouter(deps).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}

	body := rec.Body.Bytes()
	rawModels := capabilitiesAgentModelJSON(t, body)

	var decoded struct {
		Agents []struct {
			ID     string   `json:"id"`
			Models []string `json:"models"`
		} `json:"agents"`
		Providers []struct {
			ID     string   `json:"id"`
			Models []string `json:"models"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode capabilities: %v (body: %s)", err, body)
	}
	if len(decoded.Agents) != 3 {
		t.Fatalf("agents = %d, want 3 (body: %s)", len(decoded.Agents), body)
	}

	agents := make(map[string][]string, len(decoded.Agents))
	for _, agent := range decoded.Agents {
		agents[agent.ID] = agent.Models
	}
	providers := make(map[string][]string, len(decoded.Providers))
	for _, provider := range decoded.Providers {
		providers[provider.ID] = provider.Models
	}

	t.Run("listed models stay the agent list", func(t *testing.T) {
		want := []string{"claude-sonnet", "claude-opus"}
		if !slices.Equal(agents["claude"], want) {
			t.Errorf("agents[claude].models = %v, want %v, not provider models %v", agents["claude"], want, providers["claude"])
		}
	})

	t.Run("same-id provider supplies models", func(t *testing.T) {
		want := []string{"llama3", "qwen"}
		if !slices.Equal(agents["ollama"], want) {
			t.Errorf("agents[ollama].models = %v, want %v", agents["ollama"], want)
		}
	})

	t.Run("no models and no provider is an empty array", func(t *testing.T) {
		if got := string(rawModels["bare"]); got != "[]" {
			t.Errorf("agents[bare].models = %s, want []", got)
		}
		if !slices.Equal(agents["bare"], []string{}) {
			t.Errorf("agents[bare].models = %#v, want empty", agents["bare"])
		}
	})

	t.Run("provider models stay that provider's list", func(t *testing.T) {
		if !slices.Equal(providers["claude"], []string{"provider-sonnet"}) {
			t.Errorf("providers[claude].models = %v, want [provider-sonnet]", providers["claude"])
		}
		if !slices.Equal(providers["ollama"], []string{"llama3", "qwen"}) {
			t.Errorf("providers[ollama].models = %v, want [llama3 qwen]", providers["ollama"])
		}
	})
}

func capabilitiesAgentModelJSON(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("decode raw json: %v (body: %s)", err, body)
	}
	agentsVal, ok := root["agents"]
	if !ok {
		t.Fatalf("missing agents key (body: %s)", body)
	}
	var agents []map[string]json.RawMessage
	if err := json.Unmarshal(agentsVal, &agents); err != nil {
		t.Fatalf("decode agents: %v (body: %s)", err, body)
	}
	out := make(map[string]json.RawMessage, len(agents))
	for _, agent := range agents {
		idRaw, ok := agent["id"]
		if !ok {
			t.Fatalf("agent missing id (body: %s)", body)
		}
		var id string
		if err := json.Unmarshal(idRaw, &id); err != nil {
			t.Fatalf("decode agent id: %v", err)
		}
		models, ok := agent["models"]
		if !ok {
			t.Fatalf("agent %q models is missing (body: %s)", id, body)
		}
		trimmed := bytes.TrimSpace(models)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || trimmed[0] != '[' {
			t.Fatalf("agent %q models = %s, want JSON array", id, models)
		}
		out[id] = trimmed
	}
	return out
}
