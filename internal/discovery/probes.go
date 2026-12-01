package discovery

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	defaultOllamaBaseURL   = "http://localhost:11434/v1"
	defaultLMStudioBaseURL = "http://localhost:1234/v1"
	defaultProbeTimeout    = 500 * time.Millisecond
	maxProbeBodyBytes      = 1 << 20
)

type ForgeStatus struct {
	Name          string
	Path          string
	Authenticated bool
}

type knownAgentDef struct {
	id       string
	binary   string
	protocol config.Protocol
	args     []string
}

var knownAgents = []knownAgentDef{
	{id: "claude", binary: "claude", protocol: config.ProtocolACP},
	{id: "codex", binary: "codex", protocol: config.ProtocolACP},
	{id: "gemini", binary: "gemini", protocol: config.ProtocolACP},
	{id: "agy", binary: "agy", protocol: config.ProtocolACP},
	{id: "grok", binary: "grok", protocol: config.ProtocolPTY},
	{id: "t3code", binary: "t3code", protocol: config.ProtocolPTY},
	{id: "aider", binary: "aider", protocol: config.ProtocolPTY},
	{id: "opencode", binary: "opencode", protocol: config.ProtocolACP},
	{id: "goose", binary: "goose", protocol: config.ProtocolACP},
}

var knownForges = []string{"gh", "glab", "tea"}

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

func probeForge(
	ctx context.Context,
	lookPath func(string) (string, error),
	authChecker func(context.Context, string) (bool, error),
	timeout time.Duration,
	cli string,
) (ForgeStatus, bool) {
	binPath, err := lookPath(cli)
	if err != nil || strings.TrimSpace(binPath) == "" {
		return ForgeStatus{}, false
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authed, err := authChecker(probeCtx, cli)
	if err != nil {
		authed = false
	}

	return ForgeStatus{
		Name:          cli,
		Path:          binPath,
		Authenticated: authed,
	}, true
}

func defaultForgeAuthChecker(ctx context.Context, cli string) (bool, error) {
	var args []string
	switch cli {
	case "gh", "glab":
		args = []string{"auth", "status"}
	case "tea":
		args = []string{"login", "list"}
	default:
		return false, nil
	}

	cmd := exec.CommandContext(ctx, cli, args...)
	if err := cmd.Run(); err != nil {
		return false, nil
	}
	return true, nil
}
