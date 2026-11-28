package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/go-chi/chi/v5"
)

func TestCapabilitiesWorkspaceRoots(t *testing.T) {
	newRouter := func(deps server.APIDeps) chi.Router {
		r := chi.NewRouter()
		r.Route("/api/v1", func(api chi.Router) {
			server.MountHandlers(api, deps)
		})
		return r
	}

	t.Run("returns configured workspace_roots alongside existing capabilities", func(t *testing.T) {
		wantRoots := []string{"/home/dev/code", "/srv/repos"}
		deps := server.APIDeps{
			WorkspaceRoots: wantRoots,
			Agents: []config.AgentSpec{{
				ID:       "claude-local",
				Protocol: config.ProtocolACP,
				Command:  "claude",
			}},
			Providers: []config.ProviderSpec{{
				ID:      "ollama",
				BaseURL: "http://127.0.0.1:11434/v1",
				Models:  []string{"llama"},
			}},
			Skills: []skill.Skill{{
				Name:        "review",
				Description: "Review the diff",
				Path:        "/home/dev/code/skills/review.md",
				Scope:       skill.ScopeProject,
			}},
			Forges: []discovery.ForgeStatus{{
				Name:          "gh",
				Path:          "/usr/bin/gh",
				Authenticated: true,
			}},
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
		rec := httptest.NewRecorder()
		newRouter(deps).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}

		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode raw json: %v (body: %s)", err, rec.Body.String())
		}
		for _, key := range []string{"agents", "providers", "skills", "forges", "workspace_roots"} {
			val, ok := raw[key]
			if !ok {
				t.Fatalf("missing %q key in capabilities response (body: %s)", key, rec.Body.String())
			}
			if trimmed := bytes.TrimSpace(val); len(trimmed) == 0 || trimmed[0] != '[' {
				t.Fatalf("%q = %s, want JSON array", key, string(val))
			}
		}

		var body struct {
			WorkspaceRoots []string `json:"workspace_roots"`
			Agents         []struct {
				ID       string          `json:"id"`
				Protocol config.Protocol `json:"protocol"`
				Command  string          `json:"command"`
			} `json:"agents"`
			Providers []struct {
				ID      string   `json:"id"`
				BaseURL string   `json:"base_url"`
				Models  []string `json:"models"`
			} `json:"providers"`
			Skills []skill.Skill `json:"skills"`
			Forges []struct {
				Name          string `json:"name"`
				Path          string `json:"path"`
				Authenticated bool   `json:"authenticated"`
			} `json:"forges"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode capabilities: %v (body: %s)", err, rec.Body.String())
		}

		if !slices.Equal(body.WorkspaceRoots, wantRoots) {
			t.Errorf("workspace_roots = %v, want %v", body.WorkspaceRoots, wantRoots)
		}
		if len(body.Agents) != 1 || body.Agents[0].ID != "claude-local" || body.Agents[0].Protocol != config.ProtocolACP || body.Agents[0].Command != "claude" {
			t.Errorf("agents = %+v, want claude-local/acp/claude", body.Agents)
		}
		if len(body.Providers) != 1 || body.Providers[0].ID != "ollama" || body.Providers[0].BaseURL != "http://127.0.0.1:11434/v1" || !slices.Equal(body.Providers[0].Models, []string{"llama"}) {
			t.Errorf("providers = %+v, want ollama", body.Providers)
		}
		if len(body.Skills) != 1 || body.Skills[0].Name != "review" || body.Skills[0].Scope != skill.ScopeProject {
			t.Errorf("skills = %+v, want review", body.Skills)
		}
		if len(body.Forges) != 1 || body.Forges[0].Name != "gh" || body.Forges[0].Path != "/usr/bin/gh" || !body.Forges[0].Authenticated {
			t.Errorf("forges = %+v, want authenticated gh", body.Forges)
		}
	})

	for _, tc := range []struct {
		name  string
		roots []string
	}{
		{name: "nil workspace_roots encodes as empty array", roots: nil},
		{name: "empty workspace_roots encodes as empty array", roots: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
			rec := httptest.NewRecorder()
			newRouter(server.APIDeps{WorkspaceRoots: tc.roots}).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}

			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatalf("decode raw json: %v (body: %s)", err, rec.Body.String())
			}

			val, ok := raw["workspace_roots"]
			if !ok {
				t.Fatalf("missing \"workspace_roots\" key in capabilities response (body: %s)", rec.Body.String())
			}
			if got := string(bytes.TrimSpace(val)); got != "[]" {
				t.Errorf("workspace_roots = %s, want []", got)
			}
			for _, key := range []string{"agents", "providers", "skills", "forges"} {
				v, exists := raw[key]
				if !exists || string(bytes.TrimSpace(v)) != "[]" {
					t.Errorf("%q = %s (exists=%v), want []", key, string(v), exists)
				}
			}
		})
	}
}
