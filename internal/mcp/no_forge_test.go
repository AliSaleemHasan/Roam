package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/mcp"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod from %s", dir)
		}
		dir = parent
	}
}

func TestNoForgePackageOrToolsFiles(t *testing.T) {
	root := repoRoot(t)

	forbidden := []string{
		filepath.Join("internal", "forge"),
		filepath.Join("internal", "mcp", "forge_tools.go"),
	}
	for _, rel := range forbidden {
		full := filepath.Join(root, rel)
		_, err := os.Stat(full)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected %s to be removed, but stat returned: %v", rel, err)
		}
	}
}

func TestNoForgeOrDroneGoSCMDependencies(t *testing.T) {
	root := repoRoot(t)

	goModBytes, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	const droneModule = "github.com/drone/go-scm"
	if strings.Contains(string(goModBytes), droneModule) {
		t.Errorf("go.mod still references %s", droneModule)
	}

	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}

		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Errorf("parse imports of %s: %v", path, parseErr)
			return nil
		}

		rel, _ := filepath.Rel(root, path)
		for _, imp := range file.Imports {
			impPath, unquoteErr := strconv.Unquote(imp.Path.Value)
			if unquoteErr != nil {
				continue
			}
			if impPath == droneModule || strings.HasPrefix(impPath, droneModule+"/") {
				t.Errorf("%s still imports %s", rel, impPath)
			}
			if strings.HasSuffix(impPath, "/internal/forge") || strings.Contains(impPath, "/internal/forge/") {
				t.Errorf("%s still imports %s", rel, impPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

func TestVCSToolsRegisterAndRunWithoutForge(t *testing.T) {
	repoDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Roam Test",
			"GIT_AUTHOR_EMAIL=test@roam.local",
			"GIT_COMMITTER_NAME=Roam Test",
			"GIT_COMMITTER_EMAIL=test@roam.local",
			"GIT_TERMINAL_PROMPT=0",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init")
	tracked := filepath.Join(repoDir, "README.md")
	if err := os.WriteFile(tracked, []byte("initial\n"), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")

	if err := os.WriteFile(tracked, []byte("initial\nupdated\n"), 0o644); err != nil {
		t.Fatalf("modify README.md: %v", err)
	}

	reg := mcp.NewToolRegistry(10 * time.Second)
	if err := mcp.RegisterVCSTools(reg, mcp.VCSToolsConfig{
		Driver:  vcs.NewGitDriver(),
		WorkDir: repoDir,
	}); err != nil {
		t.Fatalf("RegisterVCSTools: %v", err)
	}

	schemas := reg.ListSchemas()
	if len(schemas) != 7 {
		t.Fatalf("expected 7 local VCS tools, got %d", len(schemas))
	}
	for _, s := range schemas {
		if strings.HasPrefix(s.Name, "forge.") {
			t.Errorf("unexpected forge tool registered: %s", s.Name)
		}
		if !strings.HasPrefix(s.Name, "vcs.") {
			t.Errorf("expected vcs.* tool, got %s", s.Name)
		}
	}

	raw, err := reg.Invoke(context.Background(), "vcs.status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("invoke vcs.status: %v", err)
	}
	var status vcs.StatusResult
	if err := json.Unmarshal(raw, &status); err != nil {
		t.Fatalf("unmarshal vcs.status: %v", err)
	}
	if len(status.Files) != 1 || status.Files[0].Path != "README.md" {
		t.Errorf("vcs.status files = %+v, want [README.md]", status.Files)
	}
}
