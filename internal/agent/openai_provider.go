package agent

import (
	"context"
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
	client       *OpenAIClient
	defaultModel string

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
		defaultModel: strings.TrimSpace(cfg.DefaultModel),
		sessions:     make(map[string]*openAISession),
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
	_, err := a.stream(ctx, sess, sessionID, "", input.Text)
	return err
}

func (a *OpenAIAdapter) RespondPermission(context.Context, string, PermissionReply) error {
	return &AgentError{Kind: ErrorProtocol, Message: "openai provider has no native permission prompt"}
}

func (a *OpenAIAdapter) Stop(_ context.Context, sessionID string) error {
	return a.drop(sessionID)
}

func (a *OpenAIAdapter) complete(ctx context.Context, sessionID, modelID, prompt string) (*SessionHandle, error) {
	sess := newOpenAISession()
	if err := a.register(sessionID, sess); err != nil {
		return nil, err
	}
	if _, err := a.stream(ctx, sess, sessionID, modelID, prompt); err != nil {
		_ = a.drop(sessionID)
		return nil, err
	}
	return &SessionHandle{
		SessionID: sessionID,
		Events:    sess.events,
	}, nil
}

func (a *OpenAIAdapter) stream(ctx context.Context, sess *openAISession, sessionID, modelID, prompt string) (*StreamResult, error) {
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
		Messages: []ChatMessage{{
			Role:    "user",
			Content: prompt,
		}},
	}, func(ev AgentEvent) {
		ev.SessionID = sessionID
		sess.emit(ev)
	})
	if err != nil {
		return res, err
	}
	if model != "" {
		a.rememberModel(sessionID, model)
	}
	return res, nil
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
		sess.close()
	}
	return nil
}

type openAISession struct {
	events chan AgentEvent

	mu     sync.Mutex
	model  string
	closed bool
}

func newOpenAISession() *openAISession {
	return &openAISession{
		events: make(chan AgentEvent, eventChannelBuffer),
	}
}

func (s *openAISession) emit(ev AgentEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.events <- ev:
	default:
	}
}

func (s *openAISession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.events)
}
