package discovery

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/fsnotify/fsnotify"
)

const defaultWatchDebounce = 500 * time.Millisecond

type CacheOptions struct {
	Scanner        *Scanner
	SkillRegistry  *skill.SkillRegistry
	WorkspaceRoots []string
	ConfigDirs     []string
	Debounce       time.Duration
}

type Snapshot struct {
	Agents    []config.AgentSpec    `json:"agents"`
	Providers []config.ProviderSpec `json:"providers"`
	Forges    []ForgeStatus         `json:"forges"`
	Repos     []Repo                `json:"repos"`
	Skills    []skill.Skill         `json:"skills"`
	UpdatedAt time.Time             `json:"updated_at"`
}

type DiscoveryCache struct {
	scanner        *Scanner
	skillRegistry  *skill.SkillRegistry
	workspaceRoots []string
	configDirs     []string
	debounce       time.Duration

	mu       sync.RWMutex
	snapshot Snapshot

	watchMu sync.Mutex
	watcher *fsnotify.Watcher
	watched map[string]struct{}
	closed  bool

	watchCancel context.CancelFunc
	wg          sync.WaitGroup
	closeOnce   sync.Once
}

func NewDiscoveryCache(ctx context.Context, opts CacheOptions) (*DiscoveryCache, error) {
	scanner := opts.Scanner
	if scanner == nil {
		scanner = NewScanner(Options{})
	}
	registry := opts.SkillRegistry
	if registry == nil {
		registry = skill.NewSkillRegistry(skill.Options{})
	}
	debounce := opts.Debounce
	if debounce <= 0 {
		debounce = defaultWatchDebounce
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())

	c := &DiscoveryCache{
		scanner:        scanner,
		skillRegistry:  registry,
		workspaceRoots: slices.Clone(opts.WorkspaceRoots),
		configDirs:     slices.Clone(opts.ConfigDirs),
		debounce:       debounce,
		watcher:        watcher,
		watched:        make(map[string]struct{}),
		watchCancel:    watchCancel,
	}

	if err := c.Rescan(ctx); err != nil {
		watchCancel()
		_ = watcher.Close()
		return nil, err
	}

	c.wg.Add(1)
	go c.watchLoop(watchCtx)

	return c, nil
}

func (c *DiscoveryCache) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneSnapshot(c.snapshot)
}

func (c *DiscoveryCache) Rescan(ctx context.Context) error {
	result, err := c.scanner.Scan(ctx, c.workspaceRoots)
	if err != nil {
		return err
	}

	projectDirs := repoPaths(result.Repos)
	skills, err := c.skillRegistry.Scan(ctx, projectDirs)
	if err != nil {
		return err
	}

	next := Snapshot{
		Agents:    result.Agents,
		Providers: result.Providers,
		Forges:    result.Forges,
		Repos:     result.Repos,
		Skills:    skills,
		UpdatedAt: time.Now().UTC(),
	}

	c.mu.Lock()
	c.snapshot = cloneSnapshot(next)
	c.mu.Unlock()

	c.syncWatches(projectDirs)
	return nil
}

func (c *DiscoveryCache) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		c.watchCancel()

		c.watchMu.Lock()
		c.closed = true
		closeErr = c.watcher.Close()
		c.watchMu.Unlock()

		c.wg.Wait()
	})
	return closeErr
}

func (c *DiscoveryCache) refreshSkills(ctx context.Context) {
	c.mu.RLock()
	projectDirs := repoPaths(c.snapshot.Repos)
	c.mu.RUnlock()

	skills, err := c.skillRegistry.Scan(ctx, projectDirs)
	if err != nil {
		return
	}

	c.mu.Lock()
	c.snapshot.Skills = slices.Clone(skills)
	c.snapshot.UpdatedAt = time.Now().UTC()
	c.mu.Unlock()

	c.syncWatches(projectDirs)
}

func repoPaths(repos []Repo) []string {
	if len(repos) == 0 {
		return nil
	}
	paths := make([]string, 0, len(repos))
	for _, r := range repos {
		if r.Path != "" {
			paths = append(paths, r.Path)
		}
	}
	return paths
}

func cloneSnapshot(s Snapshot) Snapshot {
	agents := make([]config.AgentSpec, len(s.Agents))
	for i, a := range s.Agents {
		agents[i] = cloneAgentSpec(a)
	}

	providers := make([]config.ProviderSpec, len(s.Providers))
	for i, p := range s.Providers {
		providers[i] = cloneProviderSpec(p)
	}

	return Snapshot{
		Agents:    agents,
		Providers: providers,
		Forges:    slices.Clone(s.Forges),
		Repos:     slices.Clone(s.Repos),
		Skills:    slices.Clone(s.Skills),
		UpdatedAt: s.UpdatedAt,
	}
}
