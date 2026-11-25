package discovery_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/skill"
)

func writeSkillFile(t *testing.T, path, name, description string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n# " + name + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write skill file %q: %v", path, err)
	}
}

func newCountingModelsServer(t *testing.T, models []string, hits *atomic.Int64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		type modelEntry struct {
			ID string `json:"id"`
		}
		resp := struct {
			Data []modelEntry `json:"data"`
		}{
			Data: make([]modelEntry, 0, len(models)),
		}
		for _, id := range models {
			resp.Data = append(resp.Data, modelEntry{ID: id})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode models response: %v", err)
		}
	}))
}

func TestDiscoveryCacheServesConcurrentReadsUnderOneMillisecondAndRescans(t *testing.T) {
	workspaceRoot := t.TempDir()
	globalSkillDir := t.TempDir()
	repo1 := createGitRepo(t, filepath.Join(workspaceRoot, "repo-one"))

	writeSkillFile(t, filepath.Join(globalSkillDir, "global-skill", "SKILL.md"), "global-skill", "Global cached skill")
	writeSkillFile(t, filepath.Join(repo1, ".agents", "skills", "repo-skill", "SKILL.md"), "repo-skill", "Repo cached skill")

	var lookPathCalls atomic.Int64
	var forgeCalls atomic.Int64
	var providerCalls atomic.Int64

	var binsMu sync.RWMutex
	fakeBins := map[string]string{
		"claude": "/fake/bin/claude",
		"gh":     "/fake/bin/gh",
	}

	ollamaSrv := newCountingModelsServer(t, []string{"qwen2.5-coder:32b"}, &providerCalls)
	defer ollamaSrv.Close()

	scanner := discovery.NewScanner(discovery.Options{
		LookPath: func(file string) (string, error) {
			lookPathCalls.Add(1)
			binsMu.RLock()
			defer binsMu.RUnlock()
			if p, ok := fakeBins[file]; ok {
				return p, nil
			}
			return "", exec.ErrNotFound
		},
		OllamaBaseURL:   ollamaSrv.URL + "/v1",
		LMStudioBaseURL: "http://127.0.0.1:1/v1",
		ForgeAuthChecker: func(_ context.Context, cli string) (bool, error) {
			forgeCalls.Add(1)
			return cli == "gh", nil
		},
		ProbeTimeout: 100 * time.Millisecond,
	})

	registry := skill.NewSkillRegistry(skill.Options{GlobalDir: globalSkillDir})

	cache, err := discovery.NewDiscoveryCache(context.Background(), discovery.CacheOptions{
		Scanner:        scanner,
		SkillRegistry:  registry,
		WorkspaceRoots: []string{workspaceRoot},
	})
	if err != nil {
		t.Fatalf("NewDiscoveryCache() unexpected error: %v", err)
	}
	defer func() {
		if err := cache.Close(); err != nil {
			t.Errorf("Close() unexpected error: %v", err)
		}
	}()

	initial := cache.Snapshot()
	if len(initial.Agents) != 1 || initial.Agents[0].ID != "claude" {
		t.Fatalf("initial Agents = %+v, want [claude]", initial.Agents)
	}
	if len(initial.Providers) != 1 || initial.Providers[0].ID != "ollama" {
		t.Fatalf("initial Providers = %+v, want [ollama]", initial.Providers)
	}
	if len(initial.Forges) != 1 || initial.Forges[0].Name != "gh" || !initial.Forges[0].Authenticated {
		t.Fatalf("initial Forges = %+v, want authenticated gh", initial.Forges)
	}
	if len(initial.Repos) != 1 || initial.Repos[0].Name != "repo-one" {
		t.Fatalf("initial Repos = %+v, want [repo-one]", initial.Repos)
	}
	if len(initial.Skills) != 2 {
		t.Fatalf("initial Skills = %+v, want 2 skills", initial.Skills)
	}

	// Mutating returned snapshot slices must not affect cached state.
	initial.Agents[0].ID = "mutated"
	if got := cache.Snapshot().Agents[0].ID; got != "claude" {
		t.Fatalf("Snapshot() returned aliased slice; got %q after caller mutation", got)
	}

	lookBefore := lookPathCalls.Load()
	forgeBefore := forgeCalls.Load()
	providerBefore := providerCalls.Load()

	// Sequential latency check: cached reads must return in < 1ms without hitting scanner/disk/network.
	for range 50 {
		start := time.Now()
		snap := cache.Snapshot()
		elapsed := time.Since(start)
		if elapsed >= time.Millisecond {
			t.Fatalf("cached Snapshot() took %v, want < 1ms", elapsed)
		}
		if len(snap.Agents) != 1 || len(snap.Skills) != 2 {
			t.Fatalf("unexpected cached snapshot contents: %+v", snap)
		}
	}

	// Concurrent reads must be thread-safe.
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				snap := cache.Snapshot()
				if len(snap.Agents) != 1 || len(snap.Providers) != 1 || len(snap.Repos) != 1 || len(snap.Skills) != 2 {
					t.Errorf("concurrent Snapshot() returned inconsistent data: %+v", snap)
					return
				}
			}
		}()
	}
	wg.Wait()

	if lookPathCalls.Load() != lookBefore || forgeCalls.Load() != forgeBefore || providerCalls.Load() != providerBefore {
		t.Fatalf(
			"cached Snapshot() triggered scanner probes: lookPath %d->%d, forge %d->%d, provider %d->%d",
			lookBefore, lookPathCalls.Load(),
			forgeBefore, forgeCalls.Load(),
			providerBefore, providerCalls.Load(),
		)
	}

	// Manual Rescan() must pick up newly available agents and repos.
	binsMu.Lock()
	fakeBins["codex"] = "/fake/bin/codex"
	binsMu.Unlock()
	createGitRepo(t, filepath.Join(workspaceRoot, "repo-two"))

	if err := cache.Rescan(context.Background()); err != nil {
		t.Fatalf("Rescan() unexpected error: %v", err)
	}

	rescanned := cache.Snapshot()
	if len(rescanned.Agents) != 2 {
		t.Fatalf("after Rescan() Agents = %+v, want 2 agents", rescanned.Agents)
	}
	if len(rescanned.Repos) != 2 {
		t.Fatalf("after Rescan() Repos = %+v, want 2 repos", rescanned.Repos)
	}
}

func TestDiscoveryCacheAutoRefreshesSkillsOnFileWriteWithDebounce(t *testing.T) {
	workspaceRoot := t.TempDir()
	globalSkillDir := t.TempDir()
	repoDir := createGitRepo(t, filepath.Join(workspaceRoot, "app-repo"))

	globalSkillPath := filepath.Join(globalSkillDir, "alpha", "SKILL.md")
	writeSkillFile(t, globalSkillPath, "alpha", "version-1")
	writeSkillFile(t, filepath.Join(repoDir, ".agents", "skills", "beta", "SKILL.md"), "beta", "initial-beta")
	if err := os.MkdirAll(filepath.Join(repoDir, ".claude", "commands"), 0o755); err != nil {
		t.Fatalf("mkdir commands dir: %v", err)
	}

	scanner := discovery.NewScanner(discovery.Options{
		LookPath: func(string) (string, error) {
			return "", exec.ErrNotFound
		},
		OllamaBaseURL:   "http://127.0.0.1:1/v1",
		LMStudioBaseURL: "http://127.0.0.1:1/v1",
		ForgeAuthChecker: func(context.Context, string) (bool, error) {
			return false, nil
		},
		ProbeTimeout: 50 * time.Millisecond,
	})
	registry := skill.NewSkillRegistry(skill.Options{GlobalDir: globalSkillDir})

	cache, err := discovery.NewDiscoveryCache(context.Background(), discovery.CacheOptions{
		Scanner:        scanner,
		SkillRegistry:  registry,
		WorkspaceRoots: []string{workspaceRoot},
	})
	if err != nil {
		t.Fatalf("NewDiscoveryCache() unexpected error: %v", err)
	}

	// Edit an existing global skill and add a new project command file.
	writeSkillFile(t, globalSkillPath, "alpha", "version-2")
	writeSkillFile(t, filepath.Join(repoDir, ".claude", "commands", "ship.md"), "ship", "Ship release")

	deadline := time.Now().Add(time.Second)
	var updatedAlpha, addedShip bool
	for time.Now().Before(deadline) {
		snap := cache.Snapshot()
		updatedAlpha = false
		addedShip = false
		for _, s := range snap.Skills {
			if s.Name == "alpha" && s.Description == "version-2" {
				updatedAlpha = true
			}
			if s.Name == "ship" && s.Description == "Ship release" && s.Scope == skill.ScopeProject {
				addedShip = true
			}
		}
		if updatedAlpha && addedShip {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	if !updatedAlpha || !addedShip {
		t.Fatalf(
			"fsnotify did not refresh cached skills within 1s (updatedAlpha=%v, addedShip=%v); skills=%+v",
			updatedAlpha, addedShip, cache.Snapshot().Skills,
		)
	}

	if err := cache.Close(); err != nil {
		t.Fatalf("Close() unexpected error: %v", err)
	}
}
