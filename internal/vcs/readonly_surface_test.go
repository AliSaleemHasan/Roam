package vcs_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func exportedMethods(t reflect.Type) []string {
	methods := make([]string, 0, t.NumMethod())
	for i := range t.NumMethod() {
		methods = append(methods, t.Method(i).Name)
	}
	slices.Sort(methods)
	return methods
}

func TestVCSReadOnlyMethodSurface(t *testing.T) {
	wantMethods := []string{"DiffFile", "DiffStat", "HeadSHA"}

	vcsType := reflect.TypeFor[vcs.VCS]()
	if got := exportedMethods(vcsType); !slices.Equal(got, wantMethods) {
		t.Errorf("vcs.VCS methods = %v, want only %v", got, wantMethods)
	}

	driverType := reflect.TypeFor[*vcs.GitDriver]()
	if !driverType.Implements(vcsType) {
		t.Errorf("*vcs.GitDriver must implement vcs.VCS")
	}
	if got := exportedMethods(driverType); !slices.Equal(got, wantMethods) {
		t.Errorf("*vcs.GitDriver methods = %v, want only %v", got, wantMethods)
	}
	for _, forbidden := range []string{"Commit", "Push", "Revert", "ReadBlob", "Status"} {
		if _, ok := driverType.MethodByName(forbidden); ok {
			t.Errorf("*vcs.GitDriver must not expose %s", forbidden)
		}
	}
}

func TestVCSPackageDropsRemovedTypesAndWriteSubcommands(t *testing.T) {
	removedTypes := map[string]bool{
		"FileStatus":   true,
		"StatusResult": true,
		"BlobResult":   true,
	}
	forbiddenGitSubcommands := map[string]bool{
		"commit":   true,
		"push":     true,
		"checkout": true,
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read internal/vcs directory: %v", err)
	}

	fset := token.NewFileSet()
	parsedFiles := 0

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		parsedFiles++

		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if removedTypes[ts.Name.Name] {
					t.Errorf("%s: removed type %s must not be exported", fset.Position(ts.Pos()), ts.Name.Name)
				}
			}
		}

		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(lit.Value)
			if err == nil && forbiddenGitSubcommands[val] {
				t.Errorf("%s: forbidden git subcommand literal %q found in non-test source", fset.Position(lit.Pos()), val)
			}
			return true
		})
	}

	if parsedFiles == 0 {
		t.Fatal("expected at least one non-test .go file in internal/vcs")
	}
}
