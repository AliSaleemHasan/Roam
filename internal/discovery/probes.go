package discovery

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	defaultOllamaBaseURL   = "http://localhost:11434/v1"
	defaultLMStudioBaseURL = "http://localhost:1234/v1"
	defaultProbeTimeout    = 500 * time.Millisecond
	defaultACPProbeTimeout = 5 * time.Second
	maxProbeBodyBytes      = 1 << 20
)

type knownAgentDef struct {
	id       string
	binary   string
	protocol config.Protocol
	args     []string
}

var knownAgents = []knownAgentDef{
	{id: "claude", binary: "claude", protocol: config.ProtocolACP},
	{id: "codex", binary: "codex", protocol: config.ProtocolACP},
	{id: "gemini", binary: "gemini", protocol: config.ProtocolACP, args: []string{"--experimental-acp"}},
	{id: "agy", binary: "agy", protocol: config.ProtocolACP, args: []string{"acp"}},
	{id: "grok", binary: "grok", protocol: config.ProtocolPTY},
	{id: "t3code", binary: "t3code", protocol: config.ProtocolPTY},
	{id: "aider", binary: "aider", protocol: config.ProtocolPTY},
	{id: "opencode", binary: "opencode", protocol: config.ProtocolACP, args: []string{"acp"}},
	{id: "goose", binary: "goose", protocol: config.ProtocolACP, args: []string{"acp"}},
}

type providerProbeTarget struct {
	id      string
	baseURL string
}

type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

func ParseModelIDs(r io.Reader) ([]string, error) {
	var payload modelsResponse
	if err := json.NewDecoder(io.LimitReader(r, maxProbeBodyBytes)).Decode(&payload); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(payload.Data))
	seen := make(map[string]struct{}, len(payload.Data))
	for _, entry := range payload.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	return models, nil
}

func scanAgents(lookPath func(string) (string, error)) []config.AgentSpec {
	discovered := make([]config.AgentSpec, 0, len(knownAgents))
	for _, def := range knownAgents {
		binPath, err := lookPath(def.binary)
		if err != nil || strings.TrimSpace(binPath) == "" {
			continue
		}
		discovered = append(discovered, config.AgentSpec{
			ID:       def.id,
			Protocol: def.protocol,
			Command:  binPath,
			Args:     slices.Clone(def.args),
		})
	}
	return discovered
}

func probeProvider(
	ctx context.Context,
	client *http.Client,
	timeout time.Duration,
	target providerProbeTarget,
) (config.ProviderSpec, bool) {
	baseURL := strings.TrimRight(strings.TrimSpace(target.baseURL), "/")
	if baseURL == "" {
		return config.ProviderSpec{}, false
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return config.ProviderSpec{}, false
	}

	resp, err := client.Do(req)
	if err != nil {
		return config.ProviderSpec{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return config.ProviderSpec{}, false
	}

	models, err := ParseModelIDs(resp.Body)
	if err != nil {
		return config.ProviderSpec{}, false
	}

	return config.ProviderSpec{
		ID:      target.id,
		BaseURL: baseURL,
		Models:  models,
	}, true
}
