package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/go-chi/chi/v5"
)

type projectDirTestEnv struct {
	t       *testing.T
	root    string
	outside string
	router  chi.Router
}

type projectDirJSON struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	VCSType string `json:"vcs_type"`
}

func newProjectDirTestEnv(t *testing.T) *projectDirTestEnv {
	t.Helper()

	base := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	root := filepath.Join(base, "workspace")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir workspace root: %v", err)
	}
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside dir: %v", err)
	}

	st, err := store.Open(context.Background(), filepath.Join(base, "roam.db"))
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		server.MountHandlers(api, server.APIDeps{
			Store:          st,
			WorkspaceRoots: []string{root},
		})
	})

	return &projectDirTestEnv{
		t:       t,
		root:    root,
		outside: outside,
		router:  r,
	}
}

func (e *projectDirTestEnv) postProject(payload map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatalf("marshal payload: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *projectDirTestEnv) listProjects() []projectDirJSON {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET /api/v1/projects status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var page struct {
		Items []projectDirJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		e.t.Fatalf("decode project list: %v (body: %s)", err, rec.Body.String())
	}
	return page.Items
}

func assertProjectDirProblem(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) server.Problem {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, server.ProblemContentType) {
		t.Fatalf("Content-Type = %q, want %q (body: %s)", ct, server.ProblemContentType, rec.Body.String())
	}
	var p server.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem+json: %v (body: %s)", err, rec.Body.String())
	}
	if p.Status != wantStatus {
		t.Errorf("problem.status = %d, want %d", p.Status, wantStatus)
	}
	if p.Code != wantCode {
		t.Errorf("problem.code = %q, want %q (body: %s)", p.Code, wantCode, rec.Body.String())
	}
	if strings.TrimSpace(p.Detail) == "" {
		t.Errorf("problem.detail is empty (body: %s)", rec.Body.String())
	}
	return p
}

func decodeCreatedProject(t *testing.T, rec *httptest.ResponseRecorder) projectDirJSON {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var resp struct {
		Project projectDirJSON `json:"project"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode created project: %v (body: %s)", err, rec.Body.String())
	}
	if resp.Project.ID == "" {
		t.Fatalf("created project id is empty (body: %s)", rec.Body.String())
	}
	return resp.Project
}

func TestCreateProjectDirectoryHandling(t *testing.T) {
	t.Run("missing directory with create_dir omitted or false returns 404 DIRECTORY_NOT_FOUND", func(t *testing.T) {
		cases := []struct {
			name    string
			payload func(path string) map[string]any
		}{
			{
				name: "create_dir omitted",
				payload: func(path string) map[string]any {
					return map[string]any{
						"name":     "Ghost",
						"path":     path,
						"init_git": false,
					}
				},
			},
			{
				name: "create_dir false",
				payload: func(path string) map[string]any {
					return map[string]any{
						"name":       "Ghost",
						"path":       path,
						"create_dir": false,
						"init_git":   false,
					}
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := newProjectDirTestEnv(t)
				target := filepath.Join(env.root, "missing-folder")

				rec := env.postProject(tc.payload(target))
				p := assertProjectDirProblem(t, rec, http.StatusNotFound, "DIRECTORY_NOT_FOUND")
				if !strings.Contains(p.Detail, "missing-folder") {
					t.Errorf("problem.detail = %q, want it to name missing folder", p.Detail)
				}

				if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("expected %s not to exist on disk, stat err = %v", target, err)
				}
				if items := env.listProjects(); len(items) != 0 {
					t.Fatalf("expected 0 projects in sqlite, got %d: %+v", len(items), items)
				}
			})
		}
	})

	t.Run("missing directory inside allowed root with create_dir true and init_git false creates folder", func(t *testing.T) {
		env := newProjectDirTestEnv(t)
		target := filepath.Join(env.root, "new-plain-project")

		rec := env.postProject(map[string]any{
			"name":       "Plain Project",
			"path":       target,
			"create_dir": true,
			"init_git":   false,
		})
		proj := decodeCreatedProject(t, rec)

		if proj.Name != "Plain Project" {
			t.Errorf("project.name = %q, want %q", proj.Name, "Plain Project")
		}
		if proj.Path != target {
			t.Errorf("project.path = %q, want %q", proj.Path, target)
		}
		if proj.VCSType != "" {
			t.Errorf("project.vcs_type = %q, want empty", proj.VCSType)
		}

		info, err := os.Stat(target)
		if err != nil {
			t.Fatalf("expected directory %s to be created on disk: %v", target, err)
		}
		if !info.IsDir() {
			t.Fatalf("expected %s to be a directory", target)
		}
		if _, err := os.Stat(filepath.Join(target, ".git")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected no .git directory when init_git=false, stat err = %v", err)
		}

		items := env.listProjects()
		if len(items) != 1 || items[0].ID != proj.ID {
			t.Fatalf("GET /api/v1/projects = %+v, want single project %s", items, proj.ID)
		}
	})

	t.Run("missing directory inside allowed root with create_dir true and init_git true creates folder and initializes git", func(t *testing.T) {
		env := newProjectDirTestEnv(t)
		target := filepath.Join(env.root, "nested", "new-git-project")

		rec := env.postProject(map[string]any{
			"name":       "Git Project",
			"path":       target,
			"create_dir": true,
			"init_git":   true,
		})
		proj := decodeCreatedProject(t, rec)

		if proj.Path != target {
			t.Errorf("project.path = %q, want %q", proj.Path, target)
		}
		if proj.VCSType != "git" {
			t.Errorf("project.vcs_type = %q, want %q", proj.VCSType, "git")
		}

		info, err := os.Stat(target)
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory %s to exist on disk (err=%v)", target, err)
		}
		gitInfo, err := os.Stat(filepath.Join(target, ".git"))
		if err != nil || !gitInfo.IsDir() {
			t.Fatalf("expected .git directory inside %s (err=%v)", target, err)
		}

		items := env.listProjects()
		if len(items) != 1 || items[0].ID != proj.ID || items[0].VCSType != "git" {
			t.Fatalf("GET /api/v1/projects = %+v, want single git project %s", items, proj.ID)
		}
	})

	t.Run("missing directory outside allowed roots with create_dir true returns 403 FORBIDDEN and does not create dir", func(t *testing.T) {
		env := newProjectDirTestEnv(t)
		target := filepath.Join(env.outside, "escaped-project")

		rec := env.postProject(map[string]any{
			"name":       "Escaped",
			"path":       target,
			"create_dir": true,
			"init_git":   true,
		})
		assertProjectDirProblem(t, rec, http.StatusForbidden, "FORBIDDEN")

		if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected outside directory %s not to be created, stat err = %v", target, err)
		}
		if items := env.listProjects(); len(items) != 0 {
			t.Fatalf("expected 0 projects in sqlite, got %d: %+v", len(items), items)
		}
	})

	t.Run("path pointing to existing regular file returns 400 BAD_REQUEST and does not create project", func(t *testing.T) {
		for _, createDir := range []bool{false, true} {
			name := "create_dir_false"
			if createDir {
				name = "create_dir_true"
			}
			t.Run(name, func(t *testing.T) {
				env := newProjectDirTestEnv(t)
				filePath := filepath.Join(env.root, "regular-file.txt")
				if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
					t.Fatalf("write regular file: %v", err)
				}

				rec := env.postProject(map[string]any{
					"name":       "Not A Dir",
					"path":       filePath,
					"create_dir": createDir,
					"init_git":   false,
				})
				assertProjectDirProblem(t, rec, http.StatusBadRequest, "BAD_REQUEST")

				if items := env.listProjects(); len(items) != 0 {
					t.Fatalf("expected 0 projects in sqlite, got %d: %+v", len(items), items)
				}
			})
		}
	})

	t.Run("existing directory with .git and init_git false returns 201 with vcs_type git", func(t *testing.T) {
		env := newProjectDirTestEnv(t)
		repoDir := filepath.Join(env.root, "existing-git-repo")
		if err := os.MkdirAll(repoDir, 0o755); err != nil {
			t.Fatalf("mkdir repoDir: %v", err)
		}
		cmd := exec.Command("git", "init", "-b", "main")
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init %s: %v\n%s", repoDir, err, out)
		}

		rec := env.postProject(map[string]any{
			"name":     "Existing Repo",
			"path":     repoDir,
			"init_git": false,
		})
		proj := decodeCreatedProject(t, rec)

		if proj.Path != repoDir {
			t.Errorf("project.path = %q, want %q", proj.Path, repoDir)
		}
		if proj.VCSType != "git" {
			t.Errorf("project.vcs_type = %q, want %q", proj.VCSType, "git")
		}

		items := env.listProjects()
		if len(items) != 1 || items[0].ID != proj.ID || items[0].VCSType != "git" {
			t.Fatalf("GET /api/v1/projects = %+v, want single git project %s", items, proj.ID)
		}
	})
}
