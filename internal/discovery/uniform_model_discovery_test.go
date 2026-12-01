package discovery_test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

func assertValidDiscoveredModels(t *testing.T, agentID string, models []string) {
	t.Helper()
	if len(models) == 0 {
		t.Fatalf("%s Models is empty; want non-empty real discovered models", agentID)
	}

	seen := make(map[string]struct{}, len(models))
	for _, m := range models {
		if m == "" {
			t.Errorf("%s contains empty model ID in %v", agentID, models)
			continue
		}
		if strings.TrimSpace(m) != m {
			t.Errorf("%s model ID %q has leading/trailing whitespace", agentID, m)
		}
		if strings.ContainsAny(m, " \t\r\n") {
			t.Errorf("%s model ID %q contains whitespace (looks like prose or unparsed label)", agentID, m)
		}
		if strings.Contains(m, "(default)") || strings.ContainsAny(m, "()") {
			t.Errorf("%s model ID %q contains parenthesized suffix such as (default)", agentID, m)
		}
		if strings.HasPrefix(m, "*") || strings.HasPrefix(m, "-") {
			t.Errorf("%s model ID %q retains bullet prefix", agentID, m)
		}
		if strings.HasSuffix(m, ":") || strings.HasSuffix(m, "...") {
			t.Errorf("%s model ID %q looks like a header/status line", agentID, m)
		}
		if _, dup := seen[m]; dup {
			t.Errorf("%s contains duplicate model ID %q in %v", agentID, m, models)
		}
		seen[m] = struct{}{}
	}
}

func TestUniformModelDiscoveryFindsRealHostAgents(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skip("agy not on PATH")
	}
	grokPath, err := exec.LookPath("grok")
	if err != nil {
		t.Skip("grok not on PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	scanner := discovery.NewScanner(discovery.Options{})
	res, err := scanner.Scan(ctx, nil)
	if err != nil {
		t.Fatalf("Scanner.Scan() unexpected error: %v", err)
	}

	agyAgent, foundAgy := findDiscoveredAgent(res.Agents, "agy")
	if !foundAgy {
		t.Fatalf("agy binary at %q was not discovered in res.Agents: %+v", agyPath, res.Agents)
	}
	if agyAgent.Protocol != config.ProtocolACP {
		t.Errorf("agy Protocol = %q, want %q", agyAgent.Protocol, config.ProtocolACP)
	}
	assertValidDiscoveredModels(t, "agy", agyAgent.Models)

	grokAgent, foundGrok := findDiscoveredAgent(res.Agents, "grok")
	if !foundGrok {
		t.Fatalf("grok binary at %q was not discovered in res.Agents: %+v", grokPath, res.Agents)
	}
	if grokAgent.Protocol != config.ProtocolPTY {
		t.Errorf("grok Protocol = %q, want %q", grokAgent.Protocol, config.ProtocolPTY)
	}
	assertValidDiscoveredModels(t, "grok", grokAgent.Models)
}

func TestMergeBundleRefreshesModelsForAllProtocols(t *testing.T) {
	user := config.Bundle{
		Agents: []config.AgentSpec{
			{
				ID:           "grok",
				Protocol:     config.ProtocolPTY,
				Command:      "/custom/bin/grok",
				Args:         []string{"--verbose"},
				EnvAllowlist: []string{"XAI_API_KEY"},
				Models:       []string{"grok-stale"},
			},
			{
				ID:           "agy",
				Protocol:     config.ProtocolACP,
				Command:      "/custom/bin/agy",
				Args:         []string{"acp", "--custom"},
				EnvAllowlist: []string{"AGY_TOKEN"},
				Models:       []string{"old-acp-model"},
			},
			{
				ID:           "aider",
				Protocol:     config.ProtocolPTY,
				Command:      "/usr/local/bin/aider",
				Args:         []string{"--no-auto-commits"},
				EnvAllowlist: []string{"OPENAI_API_KEY"},
				Models:       []string{"saved-aider-model"},
			},
			{
				ID:           "offline-pty",
				Protocol:     config.ProtocolPTY,
				Command:      "/opt/offline/agent",
				Args:         []string{"--offline"},
				EnvAllowlist: []string{"OFFLINE_KEY"},
				Models:       []string{"offline-model-1"},
			},
		},
	}

	discovered := discovery.Result{
		Agents: []config.AgentSpec{
			{
				ID:       "grok",
				Protocol: config.ProtocolPTY,
				Command:  "/home/ash/.grok/bin/grok",
				Models:   []string{"grok-4.7", "grok-4.6"},
			},
			{
				ID:       "agy",
				Protocol: config.ProtocolACP,
				Command:  "/home/ash/.local/bin/agy",
				Args:     []string{"acp"},
				Models:   []string{"gemini-4-neon-high", "claude-opus-5-5-high"},
			},
			{
				ID:       "aider",
				Protocol: config.ProtocolPTY,
				Command:  "/usr/local/bin/aider",
				Models:   nil,
			},
		},
	}

	merged := discovery.MergeBundle(user, discovered)

	grok, ok := findDiscoveredAgent(merged.Agents, "grok")
	if !ok {
		t.Fatalf("merged.Agents missing grok: %+v", merged.Agents)
	}
	wantGrokModels := []string{"grok-4.7", "grok-4.6"}
	if !reflect.DeepEqual(grok.Models, wantGrokModels) {
		t.Errorf("grok Models = %v, want %v", grok.Models, wantGrokModels)
	}
	if grok.Command != "/custom/bin/grok" {
		t.Errorf("grok Command = %q, want user override %q", grok.Command, "/custom/bin/grok")
	}
	if !reflect.DeepEqual(grok.Args, []string{"--verbose"}) {
		t.Errorf("grok Args = %v, want user override [--verbose]", grok.Args)
	}
	if !reflect.DeepEqual(grok.EnvAllowlist, []string{"XAI_API_KEY"}) {
		t.Errorf("grok EnvAllowlist = %v, want user override [XAI_API_KEY]", grok.EnvAllowlist)
	}

	agy, ok := findDiscoveredAgent(merged.Agents, "agy")
	if !ok {
		t.Fatalf("merged.Agents missing agy: %+v", merged.Agents)
	}
	wantAgyModels := []string{"gemini-4-neon-high", "claude-opus-5-5-high"}
	if !reflect.DeepEqual(agy.Models, wantAgyModels) {
		t.Errorf("agy Models = %v, want %v", agy.Models, wantAgyModels)
	}
	if !reflect.DeepEqual(agy.Args, []string{"acp", "--custom"}) {
		t.Errorf("agy Args = %v, want user override [acp --custom]", agy.Args)
	}
	if !reflect.DeepEqual(agy.EnvAllowlist, []string{"AGY_TOKEN"}) {
		t.Errorf("agy EnvAllowlist = %v, want user override [AGY_TOKEN]", agy.EnvAllowlist)
	}

	aider, ok := findDiscoveredAgent(merged.Agents, "aider")
	if !ok {
		t.Fatalf("merged.Agents missing aider: %+v", merged.Agents)
	}
	if !reflect.DeepEqual(aider.Models, []string{"saved-aider-model"}) {
		t.Errorf("aider Models = %v, want preserved [saved-aider-model] when discovery returns empty", aider.Models)
	}

	offline, ok := findDiscoveredAgent(merged.Agents, "offline-pty")
	if !ok {
		t.Fatalf("merged.Agents missing offline-pty: %+v", merged.Agents)
	}
	if !reflect.DeepEqual(offline.Models, []string{"offline-model-1"}) {
		t.Errorf("offline-pty Models = %v, want preserved [offline-model-1]", offline.Models)
	}
	if !reflect.DeepEqual(offline.Args, []string{"--offline"}) {
		t.Errorf("offline-pty Args = %v, want preserved [--offline]", offline.Args)
	}
	if !reflect.DeepEqual(offline.EnvAllowlist, []string{"OFFLINE_KEY"}) {
		t.Errorf("offline-pty EnvAllowlist = %v, want preserved [OFFLINE_KEY]", offline.EnvAllowlist)
	}
}

func TestDiscoveryHasNoPerAgentModelBranches(t *testing.T) {
	knownAgentIDs := map[string]struct{}{
		"claude":   {},
		"codex":    {},
		"gemini":   {},
		"agy":      {},
		"grok":     {},
		"t3code":   {},
		"aider":    {},
		"opencode": {},
		"goose":    {},
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("os.ReadDir(.) failed: %v", err)
	}

	fset := token.NewFileSet()
	checkedFiles := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checkedFiles++
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("parser.ParseFile(%q) failed: %v", name, err)
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.IfStmt:
					checkExprForAgentIDLiteral(t, fset, fn.Name.Name, "if condition", node.Cond, knownAgentIDs)
				case *ast.CaseClause:
					for _, expr := range node.List {
						checkExprForAgentIDLiteral(t, fset, fn.Name.Name, "switch case", expr, knownAgentIDs)
					}
				}
				return true
			})
		}
	}

	if checkedFiles == 0 {
		t.Fatal("expected to inspect at least one non-test Go file in internal/discovery")
	}
}

func checkExprForAgentIDLiteral(
	t *testing.T,
	fset *token.FileSet,
	funcName string,
	contextKind string,
	expr ast.Expr,
	agentIDs map[string]struct{},
) {
	t.Helper()
	ast.Inspect(expr, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		val, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		if _, forbidden := agentIDs[val]; forbidden {
			pos := fset.Position(lit.Pos())
			t.Errorf(
				"per-agent branch detected in %s (%s) at %s:%d: references agent ID %q",
				funcName,
				contextKind,
				filepath.Base(pos.Filename),
				pos.Line,
				val,
			)
		}
		return true
	})
}
