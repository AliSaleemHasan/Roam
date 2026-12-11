package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

const (
	defaultDiscoveryTimeout = 6 * time.Second
	defaultProbeTimeout     = 500 * time.Millisecond
	defaultACPProbeTimeout  = 5 * time.Second
	openAIReplayIdle        = 250 * time.Millisecond
	providerStopTimeout     = 5 * time.Second

	statusCompleted = "completed"
	statusTimeout   = "timeout"
)

type targetKind int

const (
	targetAgent targetKind = iota
	targetProvider
)

type catalogTarget struct {
	kind     targetKind
	agent    config.AgentSpec
	provider config.ProviderSpec
	models   []string
}

type waitKind int

const (
	waitContext waitKind = iota
	waitSend
	waitEvent
	waitClosed
	waitIdle
)

type turnState struct {
	req       RunRequest
	provider  agent.AgentProvider
	sessionID string
	runCtx    context.Context
	onEvent   func(agent.AgentEvent)
	output    strings.Builder
}

func Discover(ctx context.Context, opts DiscoverOptions) (DiscoverResponse, error) {
	bundle, err := loadCatalog(ctx, opts.ConfigDir, opts.Scanner)
	if err != nil {
		return DiscoverResponse{}, err
	}
	return discoverResponse(bundle), nil
}

func Run(ctx context.Context, req RunRequest, onEvent func(agent.AgentEvent)) (RunResponse, error) {
	bundle, err := loadCatalog(ctx, req.ConfigDir, req.Scanner)
	if err != nil {
		return RunResponse{}, err
	}
	target, err := lookupTarget(bundle, req.AgentID)
	if err != nil {
		return RunResponse{}, err
	}
	if !modelAllowed(target.models, req.ModelID) {
		return RunResponse{}, fmt.Errorf("model %q: %w", req.ModelID, ErrUnknownModel)
	}
	provider := req.Provider
	if provider == nil {
		provider, err = buildProvider(target)
		if err != nil {
			return RunResponse{}, err
		}
	}
	return runTurn(ctx, req, provider, onEvent)
}

func loadCatalog(ctx context.Context, configDir string, scanner Scanner) (config.Bundle, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	loaded, err := config.LoadDir(configDir)
	if err != nil {
		return config.Bundle{}, err
	}
	scanCtx := ctx
	if scanner == nil {
		var cancel context.CancelFunc
		scanCtx, cancel = context.WithTimeout(ctx, defaultDiscoveryTimeout)
		defer cancel()
		scanner = discovery.NewScanner(discovery.Options{
			ProbeTimeout:    defaultProbeTimeout,
			ACPProbeTimeout: defaultACPProbeTimeout,
		})
	}
	discovered, err := scanner.Scan(scanCtx, nil)
	if err != nil {
		return config.Bundle{}, fmt.Errorf("scan catalog: %w", err)
	}
	return discovery.MergeBundle(loaded, discovered), nil
}

func lookupTarget(bundle config.Bundle, agentID string) (catalogTarget, error) {
	id := strings.TrimSpace(agentID)
	for _, spec := range bundle.Agents {
		if spec.ID == id {
			return catalogTarget{kind: targetAgent, agent: spec, models: spec.Models}, nil
		}
	}
	for _, spec := range bundle.Providers {
		if spec.ID == id {
			return catalogTarget{kind: targetProvider, provider: spec, models: spec.Models}, nil
		}
	}
	return catalogTarget{}, fmt.Errorf("agent %q: %w", agentID, ErrUnknownAgent)
}

func modelAllowed(models []string, modelID string) bool {
	if len(models) == 0 {
		return true
	}
	for _, model := range models {
		if model == modelID {
			return true
		}
	}
	return false
}

func buildProvider(target catalogTarget) (agent.AgentProvider, error) {
	switch target.kind {
	case targetAgent:
		switch target.agent.Protocol {
		case config.ProtocolACP:
			return agent.NewACPAdapter(agent.ACPConfig{Agent: target.agent}), nil
		case config.ProtocolPTY:
			return agent.NewPTYAdapter(agent.PTYConfig{Agent: target.agent, StripANSI: false}), nil
		default:
			return nil, fmt.Errorf("agent %q: unsupported protocol %q: %w", target.agent.ID, target.agent.Protocol, ErrUnknownAgent)
		}
	case targetProvider:
		spec := target.provider
		apiKey, _ := config.NewSecretVault(nil).ResolveProviderKey(spec)
		model := ""
		if len(spec.Models) > 0 {
			model = spec.Models[0]
		}
		return agent.NewOpenAIAdapter(agent.OpenAIAdapterConfig{
			BaseURL:       spec.BaseURL,
			APIKey:        apiKey,
			DefaultModel:  model,
			SupportsAudio: spec.SupportsAudio,
		}), nil
	default:
		return nil, fmt.Errorf("agent %q: %w", target.agent.ID, ErrUnknownAgent)
	}
}

func discoverResponse(bundle config.Bundle) DiscoverResponse {
	resp := DiscoverResponse{
		SchemaVersion: schemaVersion,
		Agents:        make([]AgentView, 0, len(bundle.Agents)),
		Providers:     make([]ProviderView, 0, len(bundle.Providers)),
	}
	for _, spec := range bundle.Agents {
		resp.Agents = append(resp.Agents, AgentView{
			ID:       spec.ID,
			Protocol: spec.Protocol,
			Command:  spec.Command,
			Args:     slices.Clone(spec.Args),
			Models:   slices.Clone(spec.Models),
		})
	}
	for _, spec := range bundle.Providers {
		resp.Providers = append(resp.Providers, ProviderView{
			ID:      spec.ID,
			BaseURL: redactBaseURL(spec.BaseURL),
			Models:  slices.Clone(spec.Models),
		})
	}
	return resp
}

func redactBaseURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	parsed.User = nil
	return parsed.String()
}

func runTurn(ctx context.Context, req RunRequest, provider agent.AgentProvider, onEvent func(agent.AgentEvent)) (RunResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := turnContext(ctx, req.Timeout)
	defer cancel()

	sessionID := newSessionID()
	start := agent.StartRequest{
		SessionID: sessionID,
		WorkDir:   req.WorkDir,
		ModelID:   req.ModelID,
	}
	_, acp := provider.(*agent.ACPAdapter)
	if !acp {
		start.InitialPrompt = req.Prompt
	}

	handle, err := provider.StartSession(runCtx, start)
	if err != nil {
		if timeoutFired(ctx, runCtx, req.Timeout, err) {
			return responseFor(req, statusTimeout, ""), ErrTimeout
		}
		return RunResponse{}, err
	}
	sid := sessionID
	if handle != nil && handle.SessionID != "" {
		sid = handle.SessionID
	}
	defer stopProvider(provider, sid)

	var events <-chan agent.AgentEvent
	if handle != nil {
		events = handle.Events
	}
	var sendDone chan error
	if acp && req.Prompt != "" {
		sendDone = make(chan error, 1)
		go func() {
			sendDone <- provider.SendInput(runCtx, sid, agent.Input{Text: req.Prompt})
		}()
	}
	var idle time.Duration
	if _, ok := provider.(*agent.OpenAIAdapter); ok {
		idle = openAIReplayIdle
	}

	state := &turnState{
		req:       req,
		provider:  provider,
		sessionID: sid,
		runCtx:    runCtx,
		onEvent:   onEvent,
	}
	if events == nil && sendDone == nil {
		return state.response(statusCompleted), nil
	}

	for {
		ev, kind, sendErr := waitTurn(runCtx, events, sendDone, idle)
		switch kind {
		case waitContext:
			if timeoutFired(ctx, runCtx, req.Timeout, runCtx.Err()) {
				return state.response(statusTimeout), ErrTimeout
			}
			return state.response(""), runCtx.Err()
		case waitIdle:
			return state.response(statusCompleted), nil
		case waitClosed:
			// The ACP read loop closes Events before session/prompt's error is selectable.
			sendErr := awaitPrompt(runCtx, sendDone)
			if timeoutFired(ctx, runCtx, req.Timeout, sendErr) {
				return state.response(statusTimeout), ErrTimeout
			}
			if sendErr != nil {
				return state.fail(sendErr)
			}
			return state.response(statusCompleted), nil
		case waitSend:
			_, observeErr := state.drain(events)
			if timeoutFired(ctx, runCtx, req.Timeout, sendErr) {
				return state.response(statusTimeout), ErrTimeout
			}
			if observeErr != nil {
				return state.fail(observeErr)
			}
			if sendErr != nil {
				return state.fail(sendErr)
			}
			return state.response(statusCompleted), nil
		case waitEvent:
			done, observeErr := state.observe(ev)
			if observeErr != nil {
				if timeoutFired(ctx, runCtx, req.Timeout, observeErr) {
					return state.response(statusTimeout), ErrTimeout
				}
				return state.fail(observeErr)
			}
			if done {
				return state.response(statusCompleted), nil
			}
		}
	}
}

func turnContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout > 0 {
		return context.WithTimeout(parent, timeout)
	}
	return context.WithCancel(parent)
}

func timeoutFired(parent, run context.Context, timeout time.Duration, err error) bool {
	if timeout <= 0 || parent.Err() != nil {
		return false
	}
	return errors.Is(run.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
}

// awaitPrompt waits for an ACP SendInput started beside the event stream.
// A nil channel means the prompt was not sent that way.
func awaitPrompt(runCtx context.Context, sendDone <-chan error) error {
	if sendDone == nil {
		return nil
	}
	select {
	case err := <-sendDone:
		return err
	case <-runCtx.Done():
		return runCtx.Err()
	}
}

func waitTurn(runCtx context.Context, events <-chan agent.AgentEvent, sendDone <-chan error, idle time.Duration) (agent.AgentEvent, waitKind, error) {
	var timer *time.Timer
	var idleC <-chan time.Time
	if idle > 0 {
		timer = time.NewTimer(idle)
		idleC = timer.C
		defer stopTimer(timer)
	}
	select {
	case <-runCtx.Done():
		return agent.AgentEvent{}, waitContext, nil
	case err := <-sendDone:
		return agent.AgentEvent{}, waitSend, err
	case ev, ok := <-events:
		if !ok {
			return agent.AgentEvent{}, waitClosed, nil
		}
		return ev, waitEvent, nil
	case <-idleC:
		return agent.AgentEvent{}, waitIdle, nil
	}
}

func stopTimer(timer *time.Timer) {
	if timer == nil {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func stopProvider(provider agent.AgentProvider, sessionID string) {
	if provider == nil || sessionID == "" {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), providerStopTimeout)
	defer cancel()
	_ = provider.Stop(stopCtx, sessionID)
}

func (s *turnState) observe(ev agent.AgentEvent) (bool, error) {
	if s.onEvent != nil {
		s.onEvent(ev)
	}
	switch ev.Type {
	case agent.EventChunk:
		if ev.Chunk != nil && assistantStream(ev.Chunk.Stream) {
			s.output.WriteString(ev.Chunk.Text)
		}
	case agent.EventPermission:
		if ev.Permission == nil {
			return false, nil
		}
		decision := agent.PermissionDeny
		if s.req.PermissionMode == PermissionModeAllow {
			decision = agent.PermissionAllow
		}
		if err := s.provider.RespondPermission(s.runCtx, s.sessionID, agent.PermissionReply{
			PermissionID: ev.Permission.ID,
			Decision:     decision,
		}); err != nil {
			return false, err
		}
	case agent.EventStatus:
		if ev.Status == nil {
			return false, nil
		}
		switch ev.Status.State {
		case agent.StateCompleted:
			return true, nil
		case agent.StateFailed:
			msg := strings.TrimSpace(ev.Status.Message)
			if msg == "" {
				msg = "agent failed"
			}
			return false, errors.New(msg)
		}
	case agent.EventError:
		if ev.Error != nil {
			return false, ev.Error
		}
		return false, errors.New("agent error")
	}
	return false, nil
}

func (s *turnState) drain(events <-chan agent.AgentEvent) (bool, error) {
	if events == nil {
		return false, nil
	}
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return true, nil
			}
			done, err := s.observe(ev)
			if err != nil || done {
				return done, err
			}
		default:
			return false, nil
		}
	}
}

func assistantStream(stream string) bool {
	return stream == "assistant" || stream == "agent"
}

func (s *turnState) response(status string) RunResponse {
	return responseFor(s.req, status, s.output.String())
}

func (s *turnState) fail(err error) (RunResponse, error) {
	resp := s.response("")
	return resp, err
}

func responseFor(req RunRequest, status, output string) RunResponse {
	return RunResponse{
		SchemaVersion: schemaVersion,
		Status:        status,
		Agent:         req.AgentID,
		Model:         req.ModelID,
		Output:        output,
	}
}

func newSessionID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
