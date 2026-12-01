package server

import (
	"slices"
	"sync"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/skill"
)

type CatalogSnapshot struct {
	Agents    []config.AgentSpec
	Providers []config.ProviderSpec
	Skills    []skill.Skill
	Forges    []discovery.ForgeStatus
}

type LiveCatalog struct {
	mu       sync.RWMutex
	snapshot CatalogSnapshot
}

func NewLiveCatalog(initial CatalogSnapshot) *LiveCatalog {
	return &LiveCatalog{
		snapshot: cloneCatalogSnapshot(initial),
	}
}

func (c *LiveCatalog) Snapshot() CatalogSnapshot {
	if c == nil {
		return CatalogSnapshot{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneCatalogSnapshot(c.snapshot)
}

func (c *LiveCatalog) Update(next CatalogSnapshot) {
	if c == nil {
		return
	}
	cloned := cloneCatalogSnapshot(next)
	c.mu.Lock()
	c.snapshot = cloned
	c.mu.Unlock()
}

func cloneCatalogSnapshot(in CatalogSnapshot) CatalogSnapshot {
	var agents []config.AgentSpec
	if in.Agents != nil {
		agents = make([]config.AgentSpec, len(in.Agents))
		for i, a := range in.Agents {
			a.Args = slices.Clone(a.Args)
			a.EnvAllowlist = slices.Clone(a.EnvAllowlist)
			a.Models = slices.Clone(a.Models)
			agents[i] = a
		}
	}
	var providers []config.ProviderSpec
	if in.Providers != nil {
		providers = make([]config.ProviderSpec, len(in.Providers))
		for i, p := range in.Providers {
			p.Models = slices.Clone(p.Models)
			providers[i] = p
		}
	}
	return CatalogSnapshot{
		Agents:    agents,
		Providers: providers,
		Skills:    slices.Clone(in.Skills),
		Forges:    slices.Clone(in.Forges),
	}
}
