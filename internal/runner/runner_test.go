package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

const (
	testAPIKeyEnv = "ROAM_RUNNER_TEST_API_KEY"
	testTokenEnv  = "ROAM_RUNNER_TEST_TOKEN"
)

func TestDiscoverMissingConfigDirRedactsSecrets(t *testing.T) {
	secret := "sk-runner-missing-secret-9f3a"
	token := "ghp_runner-missing-token-9f3a"
	t.Setenv(testAPIKeyEnv, secret)
	t.Setenv(testTokenEnv, token)

	configDir := filepath.Join(t.TempDir(), "missing-roam")
	scanner := &fakeScanner{
		result: discovery.Result{
			Agents: []config.AgentSpec{{
				ID:       "grok",
				Protocol: config.ProtocolACP,
				Command:  "grok",
				Args:     []string{"--acp"},
				Models:   []string{"grok-2"},
			}},
			Providers: []config.ProviderSpec{{
				ID:          "ollama",
				BaseURL:     "http://127.0.0.1:11434/v1",
				APIKeyEnv:   testAPIKeyEnv,
				KeychainKey: "roam-ollama",
				Models:      []string{"qwen2.5"},
			}},
		},
	}

	resp, err := Discover(context.Background(), DiscoverOptions{
		ConfigDir: configDir,
		Scanner:   scanner,
	})
	if err != nil {
		t.Fatalf("Discover missing config dir: %v", err)
	}
	if _, statErr := os.Stat(configDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("Discover created config dir, stat err = %v", statErr)
	}
	assertDiscoverJSON(t, resp, secret, token)

	if len(resp.Agents) != 1 {
		t.Fatalf("agents = %+v, want one discovered agent", resp.Agents)
	}
	gotAgent := resp.Agents[0]
	if gotAgent.ID != "grok" || gotAgent.Command != "grok" || fmtProtocol(gotAgent.Protocol) != string(config.ProtocolACP) {
		t.Fatalf("agent = %+v, want grok acp command grok", gotAgent)
	}
	if !reflect.DeepEqual(gotAgent.Args, []string{"--acp"}) || !reflect.DeepEqual(gotAgent.Models, []string{"grok-2"}) {
		t.Fatalf("agent args/models = %v %v, want [--acp] [grok-2]", gotAgent.Args, gotAgent.Models)
	}
	if len(resp.Providers) != 1 {
		t.Fatalf("providers = %+v, want one discovered provider", resp.Providers)
	}
	gotProvider := resp.Providers[0]
	if gotProvider.ID != "ollama" || gotProvider.BaseURL != "http://127.0.0.1:11434/v1" {
		t.Fatalf("provider = %+v, want ollama at the local base URL", gotProvider)
	}
	if !reflect.DeepEqual(gotProvider.Models, []string{"qwen2.5"}) {
		t.Fatalf("provider models = %v, want [qwen2.5]", gotProvider.Models)
	}
}

func TestDiscoverMergesConfiguredAndLiveResultsRedactsSecrets(t *testing.T) {
	secret := "sk-runner-merge-secret-9f3a"
	token := "ghp_runner-merge-token-9f3a"
	t.Setenv(testAPIKeyEnv, secret)
	t.Setenv(testTokenEnv, token)

	configDir := t.TempDir()
	agentsYAML := []byte(`
agents:
  - id: claude
    protocol: acp
    command: claude
    args:
      - --acp
    models:
      - claude-old
`)
	providersYAML := []byte(`
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    api_key_env: ROAM_RUNNER_TEST_API_KEY
    keychain_key: roam-openai
    models:
      - gpt-4.1
`)
	writeFixture(t, configDir, "agents.yaml", agentsYAML)
	writeFixture(t, configDir, "providers.yaml", providersYAML)

	scanner := &fakeScanner{
		result: discovery.Result{
			Agents: []config.AgentSpec{
				{
					ID:       "claude",
					Protocol: config.ProtocolACP,
					Command:  "claude",
					Args:     []string{"--acp", "--discovered"},
					Models:   []string{"claude-sonnet"},
				},
				{
					ID:       "agy",
					Protocol: config.ProtocolACP,
					Command:  "agy",
					Args:     []string{"--acp"},
					Models:   []string{"gemini"},
				},
			},
			Providers: []config.ProviderSpec{
				{
					ID:        "openai",
					BaseURL:   "https://api.openai.com/v1",
					APIKeyEnv: testAPIKeyEnv,
					Models:    []string{"gpt-4.1", "gpt-4o"},
				},
				{
					ID:      "lmstudio",
					BaseURL: "http://127.0.0.1:1234/v1",
					Models:  []string{"local-model"},
				},
			},
		},
	}

	resp, err := Discover(context.Background(), DiscoverOptions{
		ConfigDir: configDir,
		Scanner:   scanner,
	})
	if err != nil {
		t.Fatalf("Discover merge: %v", err)
	}
	assertDiscoverJSON(t, resp, secret, token)
	assertFileUnchanged(t, filepath.Join(configDir, "agents.yaml"), agentsYAML)
	assertFileUnchanged(t, filepath.Join(configDir, "providers.yaml"), providersYAML)

	if len(resp.Agents) != 2 || resp.Agents[0].ID != "claude" || resp.Agents[1].ID != "agy" {
		t.Fatalf("agents = %+v, want claude then agy", resp.Agents)
	}
	claude := resp.Agents[0]
	if !reflect.DeepEqual(claude.Args, []string{"--acp"}) {
		t.Fatalf("claude args = %v, want configured [--acp]", claude.Args)
	}
	if !reflect.DeepEqual(claude.Models, []string{"claude-sonnet"}) {
		t.Fatalf("claude models = %v, want live [claude-sonnet]", claude.Models)
	}
	if resp.Agents[1].Command != "agy" || !reflect.DeepEqual(resp.Agents[1].Models, []string{"gemini"}) {
		t.Fatalf("agy = %+v, want command agy models [gemini]", resp.Agents[1])
	}
	if len(resp.Providers) != 2 || resp.Providers[0].ID != "openai" || resp.Providers[1].ID != "lmstudio" {
		t.Fatalf("providers = %+v, want openai then lmstudio", resp.Providers)
	}
	if !reflect.DeepEqual(resp.Providers[0].Models, []string{"gpt-4.1", "gpt-4o"}) {
		t.Fatalf("openai models = %v, want live [gpt-4.1 gpt-4o]", resp.Providers[0].Models)
	}
	if resp.Providers[1].BaseURL != "http://127.0.0.1:1234/v1" || !reflect.DeepEqual(resp.Providers[1].Models, []string{"local-model"}) {
		t.Fatalf("lmstudio = %+v, want local base URL and [local-model]", resp.Providers[1])
	}
}

func TestRunUnknownAgentAndUnknownModel(t *testing.T) {
	configDir := writeAgentConfig(t, "runner-test-agent", []string{"sonnet"})
	scanner := &fakeScanner{result: discovery.Result{
		Agents: []config.AgentSpec{{
			ID:       "runner-test-agent",
			Protocol: config.ProtocolACP,
			Command:  "runner-test-agent",
			Models:   []string{"sonnet"},
		}},
	}}
	provider := newFakeProvider()
	base := RunRequest{
		ConfigDir: configDir,
		WorkDir:   t.TempDir(),
		Prompt:    "hello",
		Scanner:   scanner,
		Provider:  provider,
	}

	unknownAgent := base
	unknownAgent.AgentID = "no-such-agent"
	unknownAgent.ModelID = "sonnet"
	_, err := callRun(t, context.Background(), unknownAgent, nil)
	if !errors.Is(err, ErrUnknownAgent) {
		t.Fatalf("unknown agent error = %v, want ErrUnknownAgent", err)
	}
	if errors.Is(err, ErrUnknownModel) {
		t.Fatal("unknown agent classified as unknown model")
	}

	unknownModel := base
	unknownModel.AgentID = "runner-test-agent"
	unknownModel.ModelID = "opus"
	_, err = callRun(t, context.Background(), unknownModel, nil)
	if !errors.Is(err, ErrUnknownModel) {
		t.Fatalf("unknown model error = %v, want ErrUnknownModel", err)
	}
	if errors.Is(err, ErrUnknownAgent) {
		t.Fatal("unknown model classified as unknown agent")
	}
	if starts := provider.startCount(); starts != 0 {
		t.Fatalf("StartSession calls = %d, want 0 for rejected runs", starts)
	}
}

func TestRunAggregatesOneTurnAndStops(t *testing.T) {
	const (
		prompt  = "say the code word zephyr"
		model   = "sonnet"
		agentID = "runner-test-agent"
	)
	configDir := writeAgentConfig(t, agentID, []string{model})
	workDir := t.TempDir()
	provider := newFakeProvider()
	provider.script = []agent.AgentEvent{
		{Type: agent.EventChunk, Chunk: &agent.Chunk{Stream: "assistant", Text: "zephyr-alpha"}},
		{Type: agent.EventChunk, Chunk: &agent.Chunk{Stream: "assistant", Text: "zephyr-beta"}},
		{Type: agent.EventStatus, Status: &agent.Status{State: agent.StateCompleted}},
	}
	var log eventLog

	resp, err := callRun(t, context.Background(), RunRequest{
		ConfigDir: configDir,
		AgentID:   agentID,
		ModelID:   model,
		WorkDir:   workDir,
		Prompt:    prompt,
		Scanner: &fakeScanner{result: discovery.Result{
			Agents: []config.AgentSpec{{
				ID:       agentID,
				Protocol: config.ProtocolACP,
				Command:  agentID,
				Models:   []string{model},
			}},
		}},
		Provider: provider,
	}, log.add)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if resp.SchemaVersion != "1" || resp.Status != "completed" || resp.Agent != agentID || resp.Model != model {
		t.Fatalf("response = %+v, want schema 1 completed %s %s", resp, agentID, model)
	}
	if resp.Output != "zephyr-alphazephyr-beta" {
		t.Fatalf("output = %q, want concatenated assistant chunks", resp.Output)
	}

	starts := provider.startsSnapshot()
	inputs := provider.inputsSnapshot()
	if len(starts) != 1 {
		t.Fatalf("StartSession calls = %d, want 1", len(starts))
	}
	if starts[0].ModelID != model || starts[0].WorkDir != workDir {
		t.Fatalf("StartSession model/workdir = %q %q, want %q %q", starts[0].ModelID, starts[0].WorkDir, model, workDir)
	}
	if promptDeliveries(starts, inputs, prompt) != 1 {
		t.Fatalf("prompt deliveries = %d, want 1 (start %+v inputs %+v)", promptDeliveries(starts, inputs, prompt), starts, inputs)
	}
	if !provider.stoppedSession(provider.sessionID()) {
		t.Fatalf("Stop calls = %v, want session %q", provider.stopsSnapshot(), provider.sessionID())
	}

	var texts []string
	sawCompleted := false
	for _, ev := range log.snapshot() {
		if ev.Type == agent.EventChunk && ev.Chunk != nil {
			texts = append(texts, ev.Chunk.Text)
		}
		if ev.Type == agent.EventStatus && ev.Status != nil && ev.Status.State == agent.StateCompleted {
			sawCompleted = true
		}
	}
	if !reflect.DeepEqual(texts, []string{"zephyr-alpha", "zephyr-beta"}) {
		t.Fatalf("callback chunk texts = %q, want the assistant chunks in order", texts)
	}
	if !sawCompleted {
		t.Fatal("callback did not receive the completed status event")
	}
}

func TestRunPermissionDefaultsToDenyAndAllowApprovesOnce(t *testing.T) {
	const agentID = "runner-test-agent"
	configDir := writeAgentConfig(t, agentID, []string{"sonnet"})
	scanner := &fakeScanner{result: discovery.Result{
		Agents: []config.AgentSpec{{
			ID:       agentID,
			Protocol: config.ProtocolACP,
			Command:  agentID,
			Models:   []string{"sonnet"},
		}},
	}}

	denyProvider := permissionProvider()
	denyResp, denyErr := callRun(t, context.Background(), RunRequest{
		ConfigDir: configDir,
		AgentID:   agentID,
		ModelID:   "sonnet",
		WorkDir:   t.TempDir(),
		Prompt:    "do the thing",
		Scanner:   scanner,
		Provider:  denyProvider,
	}, nil)
	if denyErr != nil {
		t.Fatalf("default permission Run: %v", denyErr)
	}
	if denyResp.Status != "completed" || denyResp.Output != "after-deny" {
		t.Fatalf("default permission response = %+v, want completed after-deny", denyResp)
	}
	assertPermissionReplies(t, denyProvider, agent.PermissionDeny)
	if !denyProvider.stoppedSession(denyProvider.sessionID()) {
		t.Fatal("default permission run did not Stop the provider session")
	}

	allowProvider := permissionProvider()
	allowResp, allowErr := callRun(t, context.Background(), RunRequest{
		ConfigDir:      configDir,
		AgentID:        agentID,
		ModelID:        "sonnet",
		WorkDir:        t.TempDir(),
		Prompt:         "do the thing",
		PermissionMode: PermissionModeAllow,
		Scanner:        scanner,
		Provider:       allowProvider,
	}, nil)
	if allowErr != nil {
		t.Fatalf("allow permission Run: %v", allowErr)
	}
	if allowResp.Status != "completed" || allowResp.Output != "after-allow" {
		t.Fatalf("allow permission response = %+v, want completed after-allow", allowResp)
	}
	assertPermissionReplies(t, allowProvider, agent.PermissionAllow)
	if !allowProvider.stoppedSession(allowProvider.sessionID()) {
		t.Fatal("allow permission run did not Stop the provider session")
	}
}

func TestRunTimeoutCancelsTurnAndStops(t *testing.T) {
	const agentID = "runner-test-agent"
	configDir := writeAgentConfig(t, agentID, []string{"sonnet"})
	provider := newFakeProvider()
	provider.blockUntilStop = true

	resp, err := callRun(t, context.Background(), RunRequest{
		ConfigDir: configDir,
		AgentID:   agentID,
		ModelID:   "sonnet",
		WorkDir:   t.TempDir(),
		Prompt:    "hang",
		Timeout:   200 * time.Millisecond,
		Scanner: &fakeScanner{result: discovery.Result{
			Agents: []config.AgentSpec{{
				ID:       agentID,
				Protocol: config.ProtocolACP,
				Command:  agentID,
				Models:   []string{"sonnet"},
			}},
		}},
		Provider: provider,
	}, nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("timeout error = %v, want ErrTimeout", err)
	}
	if resp.Status != "timeout" || resp.SchemaVersion != "1" {
		t.Fatalf("timeout response = %+v, want schema 1 status timeout", resp)
	}
	turn := provider.turnContext()
	if turn == nil || turn.Err() == nil {
		t.Fatal("Run did not cancel the provider turn")
	}
	if provider.startCount() != 1 {
		t.Fatalf("StartSession calls = %d, want 1", provider.startCount())
	}
	if !provider.stoppedSession(provider.sessionID()) {
		t.Fatalf("Stop calls = %v, want session %q", provider.stopsSnapshot(), provider.sessionID())
	}
}

func TestRunnerDependenciesExcludeForbiddenPackages(t *testing.T) {
	root := moduleRoot(t)
	cmd := exec.Command("go", "list", "-deps", "./internal/runner")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps ./internal/runner: %v\n%s", err, out)
	}
	forbidden := []string{
		"tailscale.com",
		"modernc.org/sqlite",
		"internal/server",
		"internal/store",
		"internal/transport",
		"internal/webui",
	}
	for _, line := range strings.Split(string(out), "\n") {
		dep := strings.TrimSpace(line)
		if dep == "" {
			continue
		}
		for _, bad := range forbidden {
			if dep == bad || strings.HasPrefix(dep, bad+"/") || strings.HasSuffix(dep, "/"+bad) || strings.Contains(dep, "/"+bad+"/") {
				t.Errorf("internal/runner depends on %s", dep)
			}
		}
	}
}

func assertDiscoverJSON(t *testing.T, resp DiscoverResponse, secrets ...string) {
	t.Helper()
	if resp.SchemaVersion != "1" {
		t.Fatalf("schema_version = %q, want 1", resp.SchemaVersion)
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal discover response: %v", err)
	}
	if !strings.Contains(string(raw), `"schema_version":"1"`) {
		t.Fatalf("discover JSON = %s, want schema_version string 1", raw)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(string(raw), secret) {
			t.Fatalf("discover JSON leaked %q: %s", secret, raw)
		}
	}
}

func assertFileUnchanged(t *testing.T, path string, before []byte) {
	t.Helper()
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("Discover mutated %s", path)
	}
}

func assertPermissionReplies(t *testing.T, provider *fakeProvider, decision agent.PermissionDecision) {
	t.Helper()
	replies := provider.repliesSnapshot()
	if len(replies) != 1 {
		t.Fatalf("permission replies = %+v, want one %s", replies, decision)
	}
	if replies[0].PermissionID != "perm-1" || replies[0].Decision != decision {
		t.Fatalf("permission reply = %+v, want id perm-1 decision %s", replies[0], decision)
	}
}

func writeAgentConfig(t *testing.T, agentID string, models []string) string {
	t.Helper()
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("agents:\n  - id: ")
	b.WriteString(agentID)
	b.WriteString("\n    protocol: acp\n    command: ")
	b.WriteString(agentID)
	b.WriteString("\n    models:\n")
	for _, model := range models {
		b.WriteString("      - ")
		b.WriteString(model)
		b.WriteString("\n")
	}
	writeFixture(t, dir, "agents.yaml", []byte(b.String()))
	return dir
}

func writeFixture(t *testing.T, dir, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func callRun(t *testing.T, ctx context.Context, req RunRequest, onEvent func(agent.AgentEvent)) (RunResponse, error) {
	t.Helper()
	type result struct {
		resp RunResponse
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := Run(ctx, req, onEvent)
		done <- result{resp, err}
	}()
	select {
	case got := <-done:
		return got.resp, got.err
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return")
		return RunResponse{}, nil
	}
}

func promptDeliveries(starts []agent.StartRequest, inputs []agent.Input, prompt string) int {
	n := 0
	for _, start := range starts {
		if start.InitialPrompt == prompt {
			n++
		}
	}
	for _, input := range inputs {
		if input.Text == prompt {
			n++
		}
	}
	return n
}

func fmtProtocol(protocol any) string {
	return fmt.Sprint(protocol)
}

var _ agent.AgentProvider = (*fakeProvider)(nil)

func moduleRoot(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Dir}}")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		t.Fatal("empty module root")
	}
	return root
}

type eventLog struct {
	mu     sync.Mutex
	events []agent.AgentEvent
}

func (l *eventLog) add(ev agent.AgentEvent) {
	l.mu.Lock()
	l.events = append(l.events, ev)
	l.mu.Unlock()
}

func (l *eventLog) snapshot() []agent.AgentEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]agent.AgentEvent, len(l.events))
	copy(out, l.events)
	return out
}

// fakeScanner and fakeProvider stand in for live ACP binaries and model servers.
type fakeScanner struct {
	mu     sync.Mutex
	result discovery.Result
	err    error
}

func (f *fakeScanner) Scan(ctx context.Context, _ []string) (discovery.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return discovery.Result{}, err
	}
	if f.err != nil {
		return discovery.Result{}, f.err
	}
	return f.result, nil
}

type fakeProvider struct {
	mu sync.Mutex

	holdForPermission bool
	blockUntilStop    bool
	allowText         string
	denyText          string
	script            []agent.AgentEvent

	replyCh  chan agent.PermissionReply
	startCtx context.Context
	starts   []agent.StartRequest
	inputs   []agent.Input
	stops    []string
	replies  []agent.PermissionReply
	sessID   string
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{replyCh: make(chan agent.PermissionReply, 1)}
}

func permissionProvider() *fakeProvider {
	provider := newFakeProvider()
	provider.holdForPermission = true
	provider.allowText = "after-allow"
	provider.denyText = "after-deny"
	provider.script = []agent.AgentEvent{{
		Type: agent.EventPermission,
		Permission: &agent.PermissionRequest{
			ID:     "perm-1",
			Title:  "write file",
			Prompt: "allow write?",
		},
	}}
	return provider
}

func (f *fakeProvider) StartSession(ctx context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	f.mu.Lock()
	f.startCtx = ctx
	f.starts = append(f.starts, req)
	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = "sess-1"
	}
	f.sessID = sessionID
	script := append([]agent.AgentEvent(nil), f.script...)
	hold := f.holdForPermission
	block := f.blockUntilStop
	allowText := f.allowText
	denyText := f.denyText
	f.mu.Unlock()

	events := make(chan agent.AgentEvent, 8)
	if block {
		return &agent.SessionHandle{SessionID: sessionID, Events: events}, nil
	}

	go func() {
		defer close(events)
		if hold {
			for _, ev := range script {
				ev.SessionID = sessionID
				if !emitEvent(ctx, events, ev) {
					return
				}
			}
			var reply agent.PermissionReply
			select {
			case <-ctx.Done():
				return
			case reply = <-f.replyCh:
			}
			text := denyText
			if reply.Decision == agent.PermissionAllow {
				text = allowText
			}
			if !emitEvent(ctx, events, agent.AgentEvent{
				Type:      agent.EventChunk,
				SessionID: sessionID,
				Chunk:     &agent.Chunk{Stream: "assistant", Text: text},
			}) {
				return
			}
			emitEvent(ctx, events, agent.AgentEvent{
				Type:      agent.EventStatus,
				SessionID: sessionID,
				Status:    &agent.Status{State: agent.StateCompleted},
			})
			return
		}
		for _, ev := range script {
			if ev.SessionID == "" {
				ev.SessionID = sessionID
			}
			if !emitEvent(ctx, events, ev) {
				return
			}
		}
	}()
	return &agent.SessionHandle{SessionID: sessionID, Events: events}, nil
}

func emitEvent(ctx context.Context, events chan<- agent.AgentEvent, ev agent.AgentEvent) bool {
	select {
	case <-ctx.Done():
		return false
	case events <- ev:
		return true
	}
}

func (f *fakeProvider) SendInput(_ context.Context, _ string, input agent.Input) error {
	f.mu.Lock()
	f.inputs = append(f.inputs, input)
	f.mu.Unlock()
	return nil
}

func (f *fakeProvider) Resume(context.Context, agent.ResumeRequest) (*agent.SessionHandle, error) {
	return nil, errors.New("resume is not used by the headless runner")
}

func (f *fakeProvider) RespondPermission(_ context.Context, _ string, reply agent.PermissionReply) error {
	f.mu.Lock()
	f.replies = append(f.replies, reply)
	hold := f.holdForPermission
	f.mu.Unlock()
	if hold {
		select {
		case f.replyCh <- reply:
		default:
		}
	}
	return nil
}

func (f *fakeProvider) Stop(_ context.Context, sessionID string) error {
	f.mu.Lock()
	f.stops = append(f.stops, sessionID)
	f.mu.Unlock()
	return nil
}

func (f *fakeProvider) startCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.starts)
}

func (f *fakeProvider) startsSnapshot() []agent.StartRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agent.StartRequest, len(f.starts))
	copy(out, f.starts)
	return out
}

func (f *fakeProvider) inputsSnapshot() []agent.Input {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agent.Input, len(f.inputs))
	copy(out, f.inputs)
	return out
}

func (f *fakeProvider) stopsSnapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.stops))
	copy(out, f.stops)
	return out
}

func (f *fakeProvider) repliesSnapshot() []agent.PermissionReply {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agent.PermissionReply, len(f.replies))
	copy(out, f.replies)
	return out
}

func (f *fakeProvider) sessionID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessID
}

func (f *fakeProvider) stoppedSession(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, got := range f.stops {
		if got == id {
			return true
		}
	}
	return false
}

func (f *fakeProvider) turnContext() context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCtx
}
