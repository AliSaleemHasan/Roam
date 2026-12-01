package discovery_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

func findDiscoveredAgent(agents []config.AgentSpec, id string) (config.AgentSpec, bool) {
	for _, a := range agents {
		if a.ID == id {
			return a, true
		}
	}
	return config.AgentSpec{}, false
}

func closedHTTPServerURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	return url
}

func TestRealACPAgentDiscoveryOnHost(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skip("agy not on PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	scanner := discovery.NewScanner(discovery.Options{})
	res, err := scanner.Scan(ctx, nil)
	if err != nil {
		t.Fatalf("Scanner.Scan() unexpected error: %v", err)
	}

	agyAgent, found := findDiscoveredAgent(res.Agents, "agy")
	if !found {
		t.Fatalf("agy binary at %q was not discovered in res.Agents: %+v", agyPath, res.Agents)
	}

	if agyAgent.Protocol != config.ProtocolACP {
		t.Errorf("agy Protocol = %q, want %q", agyAgent.Protocol, config.ProtocolACP)
	}
	wantArgs := []string{"acp"}
	if !reflect.DeepEqual(agyAgent.Args, wantArgs) {
		t.Errorf("agy Args = %v, want %v", agyAgent.Args, wantArgs)
	}
	if len(agyAgent.Models) == 0 {
		t.Errorf("agy Models is empty, want non-empty real models from agy acp")
	}
}

func TestACPProbeTimeoutIndependentFromHTTPProbeTimeout(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skip("agy not on PATH")
	}

	onlyAgy := func(bin string) (string, error) {
		if bin == "agy" {
			return agyPath, nil
		}
		return "", exec.ErrNotFound
	}
	closedURL := closedHTTPServerURL(t)

	t.Run("short HTTP ProbeTimeout does not truncate default ACP probe", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		scanner := discovery.NewScanner(discovery.Options{
			LookPath:        onlyAgy,
			OllamaBaseURL:   closedURL,
			LMStudioBaseURL: closedURL,
			ProbeTimeout:    100 * time.Millisecond,
		})
		res, err := scanner.Scan(ctx, nil)
		if err != nil {
			t.Fatalf("Scanner.Scan() unexpected error: %v", err)
		}

		agyAgent, found := findDiscoveredAgent(res.Agents, "agy")
		if !found {
			t.Fatalf("agy binary at %q was not discovered in res.Agents: %+v", agyPath, res.Agents)
		}
		if len(agyAgent.Models) == 0 {
			t.Errorf("agy Models is empty with ProbeTimeout=100ms and default ACPProbeTimeout; want non-empty real models")
		}
	})

	t.Run("short ACPProbeTimeout cancels real agy probe before completion", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		scanner := discovery.NewScanner(discovery.Options{
			LookPath:        onlyAgy,
			OllamaBaseURL:   closedURL,
			LMStudioBaseURL: closedURL,
			ProbeTimeout:    5 * time.Second,
			ACPProbeTimeout: 10 * time.Millisecond,
		})
		res, err := scanner.Scan(ctx, nil)
		if err != nil {
			t.Fatalf("Scanner.Scan() unexpected error: %v", err)
		}

		agyAgent, found := findDiscoveredAgent(res.Agents, "agy")
		if !found {
			t.Fatalf("agy binary at %q was not discovered in res.Agents: %+v", agyPath, res.Agents)
		}
		if len(agyAgent.Models) != 0 {
			t.Errorf("agy Models = %v with ACPProbeTimeout=10ms, want empty slice", agyAgent.Models)
		}
	})
}

func TestDefaultHTTPProbeTimeoutRemainsShort(t *testing.T) {
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(800 * time.Millisecond):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"slow-model"}]}`))
		case <-r.Context().Done():
		}
	}))
	defer slowSrv.Close()

	closedURL := closedHTTPServerURL(t)
	notFound := func(string) (string, error) { return "", exec.ErrNotFound }

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	scanner := discovery.NewScanner(discovery.Options{
		LookPath:        notFound,
		OllamaBaseURL:   slowSrv.URL,
		LMStudioBaseURL: closedURL,
	})

	start := time.Now()
	res, err := scanner.Scan(ctx, nil)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Scanner.Scan() unexpected error: %v", err)
	}
	if len(res.Providers) != 0 {
		t.Errorf("Providers = %+v, want empty when HTTP server takes 800ms under default 500ms ProbeTimeout", res.Providers)
	}
	if elapsed >= 2*time.Second {
		t.Errorf("Scan elapsed %v, want < 2s (default HTTP ProbeTimeout should remain 500ms, not 5s)", elapsed)
	}
}

func TestKnownACPAgentArgs(t *testing.T) {
	missingDir := t.TempDir()
	wantByID := map[string][]string{
		"agy":      {"acp"},
		"opencode": {"acp"},
		"goose":    {"acp"},
		"gemini":   {"--experimental-acp"},
	}

	lookPath := func(bin string) (string, error) {
		if _, ok := wantByID[bin]; ok {
			return filepath.Join(missingDir, "nonexistent-"+bin), nil
		}
		return "", exec.ErrNotFound
	}
	closedURL := closedHTTPServerURL(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	scanner := discovery.NewScanner(discovery.Options{
		LookPath:        lookPath,
		OllamaBaseURL:   closedURL,
		LMStudioBaseURL: closedURL,
	})
	res, err := scanner.Scan(ctx, nil)
	if err != nil {
		t.Fatalf("Scanner.Scan() unexpected error: %v", err)
	}

	for id, wantArgs := range wantByID {
		got, found := findDiscoveredAgent(res.Agents, id)
		if !found {
			t.Errorf("agent %q not discovered in res.Agents: %+v", id, res.Agents)
			continue
		}
		if got.Protocol != config.ProtocolACP {
			t.Errorf("agent %q Protocol = %q, want %q", id, got.Protocol, config.ProtocolACP)
		}
		if !reflect.DeepEqual(got.Args, wantArgs) {
			t.Errorf("agent %q Args = %v, want %v", id, got.Args, wantArgs)
		}
	}
}

func TestMergeBundleBackfillsEmptyACPArgsWithoutClobberingCustomArgs(t *testing.T) {
	t.Run("backfills empty args and refreshes models", func(t *testing.T) {
		user := config.Bundle{
			Agents: []config.AgentSpec{
				{
					ID:       "agy",
					Protocol: config.ProtocolACP,
					Command:  "/usr/local/bin/agy",
					Args:     nil,
					Models:   nil,
				},
			},
		}
		discovered := discovery.Result{
			Agents: []config.AgentSpec{
				{
					ID:       "agy",
					Protocol: config.ProtocolACP,
					Command:  "/usr/local/bin/agy",
					Args:     []string{"acp"},
					Models:   []string{"gemini-2.5-pro", "claude-sonnet-4"},
				},
			},
		}

		merged := discovery.MergeBundle(user, discovered)
		if len(merged.Agents) != 1 {
			t.Fatalf("len(merged.Agents) = %d, want 1", len(merged.Agents))
		}

		got := merged.Agents[0]
		wantArgs := []string{"acp"}
		if !reflect.DeepEqual(got.Args, wantArgs) {
			t.Errorf("merged agy Args = %v, want %v", got.Args, wantArgs)
		}
		wantModels := []string{"gemini-2.5-pro", "claude-sonnet-4"}
		if !reflect.DeepEqual(got.Models, wantModels) {
			t.Errorf("merged agy Models = %v, want %v", got.Models, wantModels)
		}

		discovered.Agents[0].Args[0] = "mutated"
		if got.Args[0] != "acp" {
			t.Errorf("merged agy Args aliases discovered slice: got %v", got.Args)
		}
	})

	t.Run("preserves custom non-empty args while refreshing models", func(t *testing.T) {
		user := config.Bundle{
			Agents: []config.AgentSpec{
				{
					ID:       "agy",
					Protocol: config.ProtocolACP,
					Command:  "/usr/local/bin/agy",
					Args:     []string{"acp", "--custom"},
					Models:   []string{"stale-model"},
				},
			},
		}
		discovered := discovery.Result{
			Agents: []config.AgentSpec{
				{
					ID:       "agy",
					Protocol: config.ProtocolACP,
					Command:  "/usr/local/bin/agy",
					Args:     []string{"acp"},
					Models:   []string{"gemini-2.5-pro", "claude-sonnet-4"},
				},
			},
		}

		merged := discovery.MergeBundle(user, discovered)
		if len(merged.Agents) != 1 {
			t.Fatalf("len(merged.Agents) = %d, want 1", len(merged.Agents))
		}

		got := merged.Agents[0]
		wantArgs := []string{"acp", "--custom"}
		if !reflect.DeepEqual(got.Args, wantArgs) {
			t.Errorf("merged agy Args = %v, want %v", got.Args, wantArgs)
		}
		wantModels := []string{"gemini-2.5-pro", "claude-sonnet-4"}
		if !reflect.DeepEqual(got.Models, wantModels) {
			t.Errorf("merged agy Models = %v, want %v", got.Models, wantModels)
		}
	})
}
