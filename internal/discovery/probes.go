package discovery

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	defaultOllamaBaseURL   = "http://localhost:11434/v1"
	defaultLMStudioBaseURL = "http://localhost:1234/v1"
	defaultProbeTimeout    = 500 * time.Millisecond
	maxProbeBodyBytes      = 1 << 20
	maxACPProbeFrameBytes  = 4 << 20
	acpProbeGraceTimeout   = 100 * time.Millisecond
	acpProtocolVersion     = 1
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

type acpProbeRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type acpProbeEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type acpSessionNewResult struct {
	SessionID string `json:"sessionId"`
	Models    *struct {
		CurrentModelID  string `json:"currentModelId,omitempty"`
		AvailableModels []struct {
			ModelID string `json:"modelId"`
			Name    string `json:"name,omitempty"`
		} `json:"availableModels,omitempty"`
	} `json:"models,omitempty"`
}

func probeACPAgentModels(ctx context.Context, timeout time.Duration, spec config.AgentSpec) []string {
	if spec.Protocol != config.ProtocolACP || strings.TrimSpace(spec.Command) == "" {
		return nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.Stderr = io.Discard

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil
	}

	var stdinMu sync.Mutex
	stdinClosed := false
	closeStdin := func() {
		stdinMu.Lock()
		if !stdinClosed {
			stdinClosed = true
			_ = stdin.Close()
		}
		stdinMu.Unlock()
	}
	writeFrame := func(req acpProbeRequest) error {
		payload, err := json.Marshal(req)
		if err != nil {
			return err
		}
		payload = append(payload, '\n')
		stdinMu.Lock()
		defer stdinMu.Unlock()
		if stdinClosed {
			return io.ErrClosedPipe
		}
		_, err = stdin.Write(payload)
		return err
	}

	stopWatch := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-probeCtx.Done():
			closeStdin()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		case <-stopWatch:
		}
	}()

	defer func() {
		close(stopWatch)
		<-watchDone
		closeStdin()

		waitDone := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(waitDone)
		}()

		select {
		case <-waitDone:
		case <-time.After(acpProbeGraceTimeout):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-waitDone
		}
	}()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxACPProbeFrameBytes)

	if err := writeFrame(acpProbeRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion":    acpProtocolVersion,
			"clientCapabilities": map[string]any{},
			"clientInfo": map[string]string{
				"name":    "roam",
				"version": "0.1.0",
			},
		},
	}); err != nil {
		return nil
	}
	if _, ok := readACPProbeResult(scanner, 1); !ok {
		return nil
	}

	cwd, err := os.Getwd()
	if err != nil || strings.TrimSpace(cwd) == "" {
		cwd = os.TempDir()
	}
	if err := writeFrame(acpProbeRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "session/new",
		Params: map[string]any{
			"cwd":        cwd,
			"mcpServers": []any{},
		},
	}); err != nil {
		return nil
	}
	rawResult, ok := readACPProbeResult(scanner, 2)
	if !ok {
		return nil
	}

	var sessionRes acpSessionNewResult
	if err := json.Unmarshal(rawResult, &sessionRes); err != nil || sessionRes.Models == nil {
		return nil
	}

	models := make([]string, 0, len(sessionRes.Models.AvailableModels))
	seen := make(map[string]struct{}, len(sessionRes.Models.AvailableModels))
	for _, entry := range sessionRes.Models.AvailableModels {
		id := strings.TrimSpace(entry.ModelID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	if len(models) == 0 {
		return nil
	}
	return models
}

func readACPProbeResult(scanner *bufio.Scanner, wantID int64) (json.RawMessage, bool) {
	want := strconv.FormatInt(wantID, 10)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var env acpProbeEnvelope
		if err := json.Unmarshal(line, &env); err != nil || env.JSONRPC != "2.0" {
			continue
		}
		if normalizeProbeRPCID(env.ID) != want {
			continue
		}
		if len(bytes.TrimSpace(env.Error)) > 0 && string(bytes.TrimSpace(env.Error)) != "null" {
			return nil, false
		}
		return env.Result, true
	}
	return nil, false
}

func normalizeProbeRPCID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if unquoted, err := strconv.Unquote(trimmed); err == nil {
		return unquoted
	}
	return trimmed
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
