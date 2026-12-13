package mcp_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func vcsGuardRepoRoot(t *testing.T) string {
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

func TestNoVCSToolsFiles(t *testing.T) {
	root := vcsGuardRepoRoot(t)

	forbidden := []string{
		filepath.Join("internal", "mcp", "vcs_tools.go"),
		filepath.Join("internal", "mcp", "vcs_forge_tools.go"),
		filepath.Join("internal", "mcp", "vcs_forge_tools_test.go"),
	}
	for _, rel := range forbidden {
		full := filepath.Join(root, rel)
		_, err := os.Stat(full)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected %s to be removed, but stat returned: %v", rel, err)
		}
	}
}

func TestMCPPackageDoesNotImportVCS(t *testing.T) {
	root := vcsGuardRepoRoot(t)
	mcpDir := filepath.Join(root, "internal", "mcp")
	fset := token.NewFileSet()

	err := filepath.WalkDir(mcpDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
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
			if impPath == "github.com/AliSaleemHasan/roam/internal/vcs" ||
				strings.HasSuffix(impPath, "/internal/vcs") ||
				strings.Contains(impPath, "/internal/vcs/") {
				t.Errorf("%s must not import %s", rel, impPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/mcp: %v", err)
	}
}

func TestMCPPackageExportsNoVCSTools(t *testing.T) {
	root := vcsGuardRepoRoot(t)
	mcpDir := filepath.Join(root, "internal", "mcp")
	fset := token.NewFileSet()

	forbiddenSymbols := map[string]bool{
		"RegisterVCSTools": true,
		"VCSToolsConfig":   true,
	}

	err := filepath.WalkDir(mcpDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Errorf("parse %s: %v", path, parseErr)
			return nil
		}

		rel, _ := filepath.Rel(root, path)
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && forbiddenSymbols[d.Name.Name] {
					t.Errorf("%s must not export symbol %s", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if forbiddenSymbols[s.Name.Name] {
							t.Errorf("%s must not export type %s", rel, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if forbiddenSymbols[name.Name] {
								t.Errorf("%s must not export value %s", rel, name.Name)
							}
						}
					}
				}
			}
		}

		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, unquoteErr := strconv.Unquote(lit.Value)
			if unquoteErr != nil {
				return true
			}
			if strings.HasPrefix(val, "vcs.") {
				t.Errorf("%s must not define VCS MCP tool %q", rel, val)
			}
			return true
		})

		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/mcp: %v", err)
	}
}
