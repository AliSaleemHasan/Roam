package discovery

import (
	"slices"

	"github.com/AliSaleemHasan/roam/internal/config"
)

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
