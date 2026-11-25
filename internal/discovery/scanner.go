package discovery

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const defaultMaxRepoDepth = 3

type Options struct {
	LookPath         func(file string) (string, error)
	OllamaBaseURL    string
	LMStudioBaseURL  string
	ForgeAuthChecker func(ctx context.Context, cli string) (bool, error)
	HTTPClient       *http.Client
	ProbeTimeout     time.Duration
	MaxRepoDepth     int
}

type Repo struct {
	Name string
	Path string
}

type Result struct {
	Agents    []config.AgentSpec
	Providers []config.ProviderSpec
	Forges    []ForgeStatus
	Repos     []Repo
}

type Scanner struct {
	lookPath         func(string) (string, error)
	ollamaBaseURL    string
	lmStudioBaseURL  string
	forgeAuthChecker func(context.Context, string) (bool, error)
	httpClient       *http.Client
	probeTimeout     time.Duration
	maxRepoDepth     int
}

func NewScanner(opts Options) *Scanner {
	lookPath := opts.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	ollamaURL := strings.TrimSpace(opts.OllamaBaseURL)
	if ollamaURL == "" {
		ollamaURL = defaultOllamaBaseURL
	}

	lmStudioURL := strings.TrimSpace(opts.LMStudioBaseURL)
	if lmStudioURL == "" {
		lmStudioURL = defaultLMStudioBaseURL
	}

	authChecker := opts.ForgeAuthChecker
	if authChecker == nil {
		authChecker = defaultForgeAuthChecker
	}

	timeout := opts.ProbeTimeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}

	maxDepth := opts.MaxRepoDepth
	if maxDepth <= 0 {
		maxDepth = defaultMaxRepoDepth
	}

	return &Scanner{
		lookPath:         lookPath,
		ollamaBaseURL:    ollamaURL,
		lmStudioBaseURL:  lmStudioURL,
		forgeAuthChecker: authChecker,
		httpClient:       client,
		probeTimeout:     timeout,
		maxRepoDepth:     maxDepth,
	}
}

func (s *Scanner) Scan(ctx context.Context, workspaceRoots []string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	providerTargets := []providerProbeTarget{
		{id: "ollama", baseURL: s.ollamaBaseURL},
		{id: "lmstudio", baseURL: s.lmStudioBaseURL},
	}

	providerSlots := make([]config.ProviderSpec, len(providerTargets))
	providerFound := make([]bool, len(providerTargets))

	forgeSlots := make([]ForgeStatus, len(knownForges))
	forgeFound := make([]bool, len(knownForges))

	var wg sync.WaitGroup

	for i, target := range providerTargets {
		wg.Add(1)
		go func(idx int, t providerProbeTarget) {
			defer wg.Done()
			if spec, ok := probeProvider(ctx, s.httpClient, s.probeTimeout, t); ok {
				providerSlots[idx] = spec
				providerFound[idx] = true
			}
		}(i, target)
	}

	for i, cli := range knownForges {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			if status, ok := probeForge(ctx, s.lookPath, s.forgeAuthChecker, s.probeTimeout, name); ok {
				forgeSlots[idx] = status
				forgeFound[idx] = true
			}
		}(i, cli)
	}

	agents := scanAgents(s.lookPath)
	repos := scanRepos(ctx, workspaceRoots, s.maxRepoDepth)

	wg.Wait()

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	providers := make([]config.ProviderSpec, 0, len(providerTargets))
	for i, ok := range providerFound {
		if ok {
			providers = append(providers, providerSlots[i])
		}
	}

	forges := make([]ForgeStatus, 0, len(knownForges))
	for i, ok := range forgeFound {
		if ok {
			forges = append(forges, forgeSlots[i])
		}
	}

	return Result{
		Agents:    agents,
		Providers: providers,
		Forges:    forges,
		Repos:     repos,
	}, nil
}

func scanRepos(ctx context.Context, workspaceRoots []string, maxDepth int) []Repo {
	if len(workspaceRoots) == 0 {
		return nil
	}

	visitedDirs := make(map[string]struct{})
	seenRepos := make(map[string]struct{})
	var repos []Repo

	for _, root := range workspaceRoots {
		if ctx.Err() != nil {
			break
		}
		walkRepos(ctx, workspaceRoots, root, 0, maxDepth, visitedDirs, seenRepos, &repos)
	}

	sort.Slice(repos, func(i, j int) bool {
		return repos[i].Path < repos[j].Path
	})

	return repos
}

func walkRepos(
	ctx context.Context,
	workspaceRoots []string,
	dir string,
	depth int,
	maxDepth int,
	visitedDirs map[string]struct{},
	seenRepos map[string]struct{},
	repos *[]Repo,
) {
	if ctx.Err() != nil {
		return
	}

	resolvedDir, err := config.ValidateWorkspacePath(workspaceRoots, dir)
	if err != nil {
		return
	}

	info, err := os.Stat(resolvedDir)
	if err != nil || !info.IsDir() {
		return
	}

	if _, seen := visitedDirs[resolvedDir]; seen {
		return
	}
	visitedDirs[resolvedDir] = struct{}{}

	if _, err := os.Stat(filepath.Join(resolvedDir, ".git")); err == nil {
		if _, dup := seenRepos[resolvedDir]; !dup {
			seenRepos[resolvedDir] = struct{}{}
			*repos = append(*repos, Repo{
				Name: filepath.Base(resolvedDir),
				Path: resolvedDir,
			})
		}
		return
	}

	if depth >= maxDepth {
		return
	}

	entries, err := os.ReadDir(resolvedDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if name == ".git" {
			continue
		}
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		walkRepos(ctx, workspaceRoots, filepath.Join(resolvedDir, name), depth+1, maxDepth, visitedDirs, seenRepos, repos)
	}
}

func MergeBundle(user config.Bundle, discovered Result) config.Bundle {
	merged := config.Bundle{
		Config: config.Config{
			WorkspaceRoots: slices.Clone(user.Config.WorkspaceRoots),
			Defaults:       user.Config.Defaults,
		},
		Agents:    make([]config.AgentSpec, 0, len(user.Agents)+len(discovered.Agents)),
		Providers: make([]config.ProviderSpec, 0, len(user.Providers)+len(discovered.Providers)),
	}

	seenAgents := make(map[string]struct{}, len(user.Agents)+len(discovered.Agents))
	for _, a := range user.Agents {
		merged.Agents = append(merged.Agents, cloneAgentSpec(a))
		if a.ID != "" {
			seenAgents[a.ID] = struct{}{}
		}
	}
	for _, a := range discovered.Agents {
		if a.ID == "" {
			continue
		}
		if _, exists := seenAgents[a.ID]; exists {
			continue
		}
		seenAgents[a.ID] = struct{}{}
		merged.Agents = append(merged.Agents, cloneAgentSpec(a))
	}

	seenProviders := make(map[string]struct{}, len(user.Providers)+len(discovered.Providers))
	for _, p := range user.Providers {
		merged.Providers = append(merged.Providers, cloneProviderSpec(p))
		if p.ID != "" {
			seenProviders[p.ID] = struct{}{}
		}
	}
	for _, p := range discovered.Providers {
		if p.ID == "" {
			continue
		}
		if _, exists := seenProviders[p.ID]; exists {
			continue
		}
		seenProviders[p.ID] = struct{}{}
		merged.Providers = append(merged.Providers, cloneProviderSpec(p))
	}

	return merged
}

func cloneAgentSpec(a config.AgentSpec) config.AgentSpec {
	a.Args = slices.Clone(a.Args)
	a.EnvAllowlist = slices.Clone(a.EnvAllowlist)
	return a
}

func cloneProviderSpec(p config.ProviderSpec) config.ProviderSpec {
	p.Models = slices.Clone(p.Models)
	return p
}
