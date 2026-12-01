package server_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/go-chi/chi/v5"
	_ "modernc.org/sqlite"
)

func TestCapabilitiesAndProjectsOmitForge(t *testing.T) {
	t.Run("GET /api/v1/capabilities returns agents, providers, skills, workspace_roots without forges", func(t *testing.T) {
		r := chi.NewRouter()
		r.Route("/api/v1", func(api chi.Router) {
			server.MountHandlers(api, server.APIDeps{
				WorkspaceRoots: []string{"/workspace"},
				Agents: []config.AgentSpec{{
					ID:       "claude",
					Protocol: config.ProtocolACP,
					Command:  "claude",
				}},
				Providers: []config.ProviderSpec{{
					ID:      "ollama",
					BaseURL: "http://127.0.0.1:11434/v1",
					Models:  []string{"llama3"},
				}},
				Skills: []skill.Skill{{
					Name:        "review",
					Description: "Review changes",
					Path:        "/workspace/skills/review.md",
					Scope:       skill.ScopeProject,
				}},
			})
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/capabilities status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}

		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode capabilities JSON: %v (body: %s)", err, rec.Body.String())
		}

		for _, key := range []string{"agents", "providers", "skills", "workspace_roots"} {
			if _, ok := raw[key]; !ok {
				t.Errorf("capabilities response missing required key %q (body: %s)", key, rec.Body.String())
			}
		}
		if _, exists := raw["forges"]; exists {
			t.Errorf("capabilities response must not include %q key (body: %s)", "forges", rec.Body.String())
		}
	})

	t.Run("POST and GET /api/v1/projects omit forge_type and forge_remote with existing roam.db schema", func(t *testing.T) {
		ctx := context.Background()
		tmpDir := t.TempDir()
		dbPath := filepath.Join(tmpDir, "roam.db")

		workspaceRoot := filepath.Join(tmpDir, "workspaces")
		legacyProjDir := filepath.Join(workspaceRoot, "legacy-repo")
		newProjDir := filepath.Join(workspaceRoot, "new-repo")
		for _, dir := range []string{legacyProjDir, newProjDir} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", dir, err)
			}
		}

		initialStore, err := store.Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("initial store.Open: %v", err)
		}
		if err := initialStore.Close(); err != nil {
			t.Fatalf("initial store.Close: %v", err)
		}

		// Populate a legacy row with non-empty forge_type and forge_remote columns
		// matching an existing roam.db created with 0001_init.sql.
		rawDB, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("sql.Open legacy roam.db: %v", err)
		}
		_, err = rawDB.ExecContext(ctx, `
			INSERT INTO projects (id, name, path, vcs_type, forge_type, forge_remote, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, "proj-legacy", "Legacy Repo", legacyProjDir, "git", "github", "https://github.com/example/legacy-repo", time.Now().Unix())
		if err != nil {
			_ = rawDB.Close()
			t.Fatalf("seed legacy project row: %v", err)
		}
		if err := rawDB.Close(); err != nil {
			t.Fatalf("close raw legacy db: %v", err)
		}

		// Reopen the existing roam.db via store.Open to confirm schema compatibility.
		st, err := store.Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("reopen existing roam.db: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		r := chi.NewRouter()
		r.Route("/api/v1", func(api chi.Router) {
			server.MountHandlers(api, server.APIDeps{
				Store:          st,
				WorkspaceRoots: []string{workspaceRoot},
			})
		})

		// GET /api/v1/projects must omit forge_type and forge_remote even for legacy rows.
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
		getRec := httptest.NewRecorder()
		r.ServeHTTP(getRec, getReq)

		if getRec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/projects status = %d, want %d (body: %s)", getRec.Code, http.StatusOK, getRec.Body.String())
		}

		var listResp struct {
			Items []map[string]json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("decode GET /api/v1/projects: %v (body: %s)", err, getRec.Body.String())
		}
		if len(listResp.Items) != 1 {
			t.Fatalf("GET /api/v1/projects returned %d items, want 1 (body: %s)", len(listResp.Items), getRec.Body.String())
		}
		for _, forbidden := range []string{"forge_type", "forge_remote"} {
			if _, exists := listResp.Items[0][forbidden]; exists {
				t.Errorf("GET /api/v1/projects item must not contain %q (body: %s)", forbidden, getRec.Body.String())
			}
		}

		// POST /api/v1/projects must also omit forge_type and forge_remote.
		createBody, err := json.Marshal(map[string]any{
			"name": "New Repo",
			"path": newProjDir,
		})
		if err != nil {
			t.Fatalf("marshal create request: %v", err)
		}
		postReq := httptest.NewRequest(http.MethodPost, "/api/v1/projects", bytes.NewReader(createBody))
		postReq.Header.Set("Content-Type", "application/json")
		postRec := httptest.NewRecorder()
		r.ServeHTTP(postRec, postReq)

		if postRec.Code != http.StatusCreated {
			t.Fatalf("POST /api/v1/projects status = %d, want %d (body: %s)", postRec.Code, http.StatusCreated, postRec.Body.String())
		}

		var createResp struct {
			Project map[string]json.RawMessage `json:"project"`
		}
		if err := json.Unmarshal(postRec.Body.Bytes(), &createResp); err != nil {
			t.Fatalf("decode POST /api/v1/projects: %v (body: %s)", err, postRec.Body.String())
		}
		for _, required := range []string{"id", "name", "path"} {
			if _, ok := createResp.Project[required]; !ok {
				t.Errorf("POST /api/v1/projects response missing %q (body: %s)", required, postRec.Body.String())
			}
		}
		for _, forbidden := range []string{"forge_type", "forge_remote"} {
			if _, exists := createResp.Project[forbidden]; exists {
				t.Errorf("POST /api/v1/projects response must not contain %q (body: %s)", forbidden, postRec.Body.String())
			}
		}
	})
}
