package mcp_test

import (
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
