package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// OpenAIAdapterConfig configures an OpenAI-compatible AgentProvider.
type OpenAIAdapterConfig struct {
	BaseURL       string
	APIKey        string
	DefaultModel  string
	SupportsAudio bool
}

// OpenAIAdapter implements AgentProvider over an OpenAI-compatible chat completions endpoint.
type OpenAIAdapter struct {
	client        *OpenAIClient
	defaultModel  string
	supportsAudio bool

	mu       sync.Mutex
	sessions map[string]*openAISession
}

var _ AgentProvider = (*OpenAIAdapter)(nil)

func NewOpenAIAdapter(cfg OpenAIAdapterConfig) *OpenAIAdapter {
	return &OpenAIAdapter{
		client: NewOpenAIClient(OpenAIClientConfig{
			BaseURL:       cfg.BaseURL,
			APIKey:        cfg.APIKey,
			SupportsAudio: cfg.SupportsAudio,
		}),
		defaultModel:  strings.TrimSpace(cfg.DefaultModel),
		supportsAudio: cfg.SupportsAudio,
		sessions:      make(map[string]*openAISession),
	}
}

func (a *OpenAIAdapter) StartSession(ctx context.Context, req StartRequest) (*SessionHandle, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session_id is required"}
	}
	return a.complete(ctx, req.SessionID, req.ModelID, req.InitialPrompt)
}

func (a *OpenAIAdapter) Resume(ctx context.Context, req ResumeRequest) (*SessionHandle, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session_id is required"}
	}
	return a.complete(ctx, req.SessionID, req.ModelID, req.OverridePrompt)
}

func (a *OpenAIAdapter) SendInput(ctx context.Context, sessionID string, input Input) error {
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: "unknown session " + sessionID}
	}
	message := ChatMessage{Role: "user", Content: input.Text}
	if input.Audio != nil {
		var buildErr error
		message, buildErr = BuildAudioUserMessage(a.supportsAudio, input.Text, *input.Audio)
		if buildErr != nil {
			return buildErr
		}
	}
	if !sess.track() {
		return &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	}
	defer sess.finishTurn()
	if ctx != nil && ctx.Err() != nil {
		return classifyContextError(ctx.Err())
	}
	turnCtx, cancel := sess.callerContext(ctx)
	defer cancel()
	_, err := a.stream(turnCtx, sess, sessionID, "", message, sess.emit)
	if err != nil && turnCtx.Err() == nil {
		sess.emit(streamErrorEvent(sessionID, err))
	}
	return err
}

func (a *OpenAIAdapter) RespondPermission(context.Context, string, PermissionReply) error {
	return &AgentError{Kind: ErrorProtocol, Message: "openai provider has no native permission prompt"}
}

func (a *OpenAIAdapter) Stop(_ context.Context, sessionID string) error {
	return a.drop(sessionID)
}

func (a *OpenAIAdapter) complete(ctx context.Context, sessionID, modelID, prompt string) (*SessionHandle, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, classifyContextError(ctx.Err())
	}
	sess := newOpenAISession()
	if err := a.register(sessionID, sess); err != nil {
		sess.cancel()
		return nil, err
	}
	turnCtx, cancel := sess.callerContext(ctx)
	var queued []AgentEvent
	_, err := a.stream(turnCtx, sess, sessionID, modelID, ChatMessage{Role: "user", Content: prompt}, func(ev AgentEvent) {
		queued = append(queued, ev)
	})
	cancel()
	if err != nil {
		_ = a.drop(sessionID)
		return nil, err
	}
	if !sess.track() {
		return nil, &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	}
	go func() {
		defer sess.finishTurn()
		sess.turnMu.Lock()
		defer sess.turnMu.Unlock()
		for _, ev := range queued {
			sess.emit(ev)
		}
	}()
	return &SessionHandle{
		SessionID: sessionID,
		Events:    sess.events,
	}, nil
}

func (a *OpenAIAdapter) stream(ctx context.Context, sess *openAISession, sessionID, modelID string, message ChatMessage, onEvent func(AgentEvent)) (*StreamResult, error) {
	sess.turnMu.Lock()
	defer sess.turnMu.Unlock()
	if sess.isClosed() {
		return nil, &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	}
	model := strings.TrimSpace(modelID)
	if model == "" {
		model = a.modelFor(sessionID)
	}
	if model == "" {
		model = a.defaultModel
	}
	res, err := a.client.StreamChat(ctx, ChatCompletionRequest{
		SessionID: sessionID,
		Model:     model,
		Messages:  []ChatMessage{message},
	}, func(ev AgentEvent) {
		ev.SessionID = sessionID
		if onEvent != nil {
			onEvent(ev)
		}
	})
	if err != nil {
		return res, err
	}
	if model != "" {
		a.rememberModel(sessionID, model)
	}
	return res, nil
}

func streamErrorEvent(sessionID string, err error) AgentEvent {
	var agentErr *AgentError
	if !errors.As(err, &agentErr) || agentErr == nil {
		agentErr = &AgentError{Kind: ErrorProtocol, Message: "openai request failed"}
	}
	return AgentEvent{
		Type:      EventError,
		SessionID: sessionID,
		Error:     agentErr,
	}
}

func (a *OpenAIAdapter) modelFor(sessionID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	sess := a.sessions[sessionID]
	if sess == nil {
		return ""
	}
	return sess.model
}

func (a *OpenAIAdapter) rememberModel(sessionID, model string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sess := a.sessions[sessionID]; sess != nil {
		sess.model = model
	}
}

func (a *OpenAIAdapter) getSession(sessionID string) (*openAISession, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sess, ok := a.sessions[sessionID]
	return sess, ok
}

func (a *OpenAIAdapter) register(sessionID string, sess *openAISession) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.sessions[sessionID]; exists {
		return &AgentError{Kind: ErrorProtocol, Message: "session " + sessionID + " already active"}
	}
	a.sessions[sessionID] = sess
	return nil
}

func (a *OpenAIAdapter) drop(sessionID string) error {
	a.mu.Lock()
	sess := a.sessions[sessionID]
	delete(a.sessions, sessionID)
	a.mu.Unlock()
	if sess != nil {
		sess.shutdown()
	}
	return nil
}

type openAISession struct {
	events chan AgentEvent
	stopCh chan struct{}
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	turnMu sync.Mutex
	wg     sync.WaitGroup
	model  string
	closed bool
}

func newOpenAISession() *openAISession {
	ctx, cancel := context.WithCancel(context.Background())
	return &openAISession{
		events: make(chan AgentEvent, eventChannelBuffer),
		stopCh: make(chan struct{}),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (s *openAISession) callerContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(s.ctx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func (s *openAISession) track() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.wg.Add(1)
	return true
}

func (s *openAISession) finishTurn() {
	s.wg.Done()
}

func (s *openAISession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *openAISession) emit(ev AgentEvent) {
	select {
	case <-s.stopCh:
	case s.events <- ev:
	}
}

func (s *openAISession) shutdown() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	close(s.stopCh)
	s.wg.Wait()
	close(s.events)
}
