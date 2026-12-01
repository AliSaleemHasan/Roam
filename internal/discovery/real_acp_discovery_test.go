package discovery_test

import (
	"context"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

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

	var agyAgent config.AgentSpec
	found := false
	for _, a := range res.Agents {
		if a.ID == "agy" {
			agyAgent = a
			found = true
			break
		}
	}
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

func TestScannerOptionsAcceptsACPProbeTimeout(t *testing.T) {
	scanner := discovery.NewScanner(discovery.Options{
		ACPProbeTimeout: 5 * time.Second,
	})
	if scanner == nil {
		t.Fatal("NewScanner() returned nil")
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
