package discovery_test

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/discovery"
)

func TestNoForgeProbeInScanner(t *testing.T) {
	binDir := t.TempDir()
	markerDir := t.TempDir()

	forges := []string{"gh", "glab", "tea"}
	for _, cli := range forges {
		markerPath := filepath.Join(markerDir, cli+".invoked")
		script := "#!/bin/sh\necho invoked > \"" + markerPath + "\"\nexit 0\n"
		binPath := filepath.Join(binDir, cli)
		if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
			t.Fatalf("write fake %s binary: %v", cli, err)
		}
	}

	t.Setenv("PATH", binDir)

	scanner := discovery.NewScanner(discovery.Options{
		OllamaBaseURL:   "http://127.0.0.1:1",
		LMStudioBaseURL: "http://127.0.0.1:1",
		ProbeTimeout:    50 * time.Millisecond,
	})

	if _, err := scanner.Scan(context.Background(), nil); err != nil {
		t.Fatalf("Scanner.Scan returned error: %v", err)
	}

	for _, cli := range forges {
		markerPath := filepath.Join(markerDir, cli+".invoked")
		if _, err := os.Stat(markerPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Scanner.Scan unexpectedly invoked forge CLI %q (marker %s exists, stat err=%v)", cli, markerPath, err)
		}
	}
}

func TestNoForgeTypesInDiscovery(t *testing.T) {
	if _, ok := reflect.TypeOf(discovery.Result{}).FieldByName("Forges"); ok {
		t.Errorf("discovery.Result still has Forges field")
	}
	if _, ok := reflect.TypeOf(discovery.Snapshot{}).FieldByName("Forges"); ok {
		t.Errorf("discovery.Snapshot still has Forges field")
	}
	if _, ok := reflect.TypeOf(discovery.Options{}).FieldByName("ForgeAuthChecker"); ok {
		t.Errorf("discovery.Options still has ForgeAuthChecker field")
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read internal/discovery dir: %v", err)
	}

	forbiddenDecls := map[string]string{
		"ForgeStatus":             "type",
		"knownForges":             "var",
		"probeForge":              "func",
		"defaultForgeAuthChecker": "func",
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if kind, bad := forbiddenDecls[d.Name.Name]; bad {
					t.Errorf("%s still declares forbidden %s %q", name, kind, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if kind, bad := forbiddenDecls[s.Name.Name]; bad {
							t.Errorf("%s still declares forbidden %s %q", name, kind, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, ident := range s.Names {
							if kind, bad := forbiddenDecls[ident.Name]; bad {
								t.Errorf("%s still declares forbidden %s %q", name, kind, ident.Name)
							}
						}
					}
				}
			}
		}
	}
}
