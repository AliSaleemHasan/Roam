package discovery

import (
	"net/url"
	"slices"
	"strings"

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

	agentIndexByID := make(map[string]int, len(user.Agents)+len(discovered.Agents))
	for _, a := range user.Agents {
		merged.Agents = append(merged.Agents, cloneAgentSpec(a))
		if a.ID != "" {
			agentIndexByID[a.ID] = len(merged.Agents) - 1
		}
	}
	for _, a := range discovered.Agents {
		if a.ID == "" {
			continue
		}
		if idx, exists := agentIndexByID[a.ID]; exists {
			if merged.Agents[idx].Protocol == config.ProtocolACP && a.Protocol == config.ProtocolACP {
				if len(merged.Agents[idx].Args) == 0 && len(a.Args) > 0 {
					merged.Agents[idx].Args = slices.Clone(a.Args)
				}
				if len(a.Models) > 0 {
					merged.Agents[idx].Models = slices.Clone(a.Models)
				}
			}
			continue
		}
		agentIndexByID[a.ID] = len(merged.Agents)
		merged.Agents = append(merged.Agents, cloneAgentSpec(a))
	}

	providerIndexByID := make(map[string]int, len(user.Providers)+len(discovered.Providers))
	for _, p := range user.Providers {
		merged.Providers = append(merged.Providers, cloneProviderSpec(p))
		if p.ID != "" {
			providerIndexByID[p.ID] = len(merged.Providers) - 1
		}
	}
	for _, p := range discovered.Providers {
		if p.ID == "" {
			continue
		}
		if idx, exists := providerIndexByID[p.ID]; exists {
			existingURL := normalizeBaseURL(merged.Providers[idx].BaseURL)
			discoveredURL := normalizeBaseURL(p.BaseURL)
			if existingURL != "" && existingURL == discoveredURL && len(p.Models) > 0 {
				merged.Providers[idx].Models = slices.Clone(p.Models)
			}
			continue
		}
		providerIndexByID[p.ID] = len(merged.Providers)
		merged.Providers = append(merged.Providers, cloneProviderSpec(p))
	}

	return merged
}

func normalizeBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func cloneAgentSpec(a config.AgentSpec) config.AgentSpec {
	a.Args = slices.Clone(a.Args)
	a.EnvAllowlist = slices.Clone(a.EnvAllowlist)
	a.Models = slices.Clone(a.Models)
	return a
}

func cloneProviderSpec(p config.ProviderSpec) config.ProviderSpec {
	p.Models = slices.Clone(p.Models)
	return p
}
