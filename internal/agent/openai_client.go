package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	DefaultOpenAIConnectTimeout = 15 * time.Second
	DefaultOpenAIIdleTimeout    = 90 * time.Second
	DefaultOpenAIMaxRetries     = 2

	defaultRetryBaseDelay = 250 * time.Millisecond
	maxRetryDelay         = 5 * time.Second
	maxErrorBodyBytes     = 64 * 1024
)

// OpenAIClientConfig configures an OpenAI-compatible /chat/completions streaming client.
type OpenAIClientConfig struct {
	BaseURL        string
	APIKey         string
	SupportsAudio  bool
	HTTPClient     *http.Client
	ConnectTimeout time.Duration
	IdleTimeout    time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
}

// ToolCallFunction carries a streamed or completed tool call name and JSON arguments.
type ToolCallFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// ToolCall represents an OpenAI-compatible tool call entry on an assistant message.
type ToolCall struct {
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"`
	Function ToolCallFunction `json:"function"`
}

// ChatMessage is an OpenAI-compatible chat message supporting text, multimodal parts, and tool calls.
type ChatMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ChatCompletionRequest is the request payload for streaming chat completions.
type ChatCompletionRequest struct {
	SessionID string        `json:"-"`
	Model     string        `json:"model"`
	Messages  []ChatMessage `json:"messages"`
	Tools     []any         `json:"tools,omitempty"`
	Stream    bool          `json:"stream"`
}

// StreamResult summarizes the completed assistant turn from an SSE stream.
type StreamResult struct {
	Content      string
	FinishReason string
	ToolCalls    []ToolCall
}

// OpenAIClient streams chat completions from any OpenAI-compatible HTTP endpoint.
type OpenAIClient struct {
	cfg        OpenAIClientConfig
	httpClient *http.Client
}

// NewOpenAIClient creates an OpenAIClient with the supplied configuration.
func NewOpenAIClient(cfg OpenAIClientConfig) *OpenAIClient {
	connectTimeout := cfg.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = DefaultOpenAIConnectTimeout
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		transport := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   connectTimeout,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   connectTimeout,
			ExpectContinueTimeout: 1 * time.Second,
			ResponseHeaderTimeout: connectTimeout,
		}
		httpClient = &http.Client{Transport: transport}
	}

	return &OpenAIClient{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

// StreamChat executes a streaming chat completion request and emits normalized AgentEvents.
func (c *OpenAIClient) StreamChat(ctx context.Context, req ChatCompletionRequest, onEvent func(AgentEvent)) (*StreamResult, error) {
	endpoint, err := buildChatCompletionsURL(c.cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if !c.cfg.SupportsAudio && messagesContainAudio(req.Messages) {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "selected model does not support audio input",
		}
	}

	req.Stream = true
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed to encode chat completion request",
			Err:     err,
		}
	}

	maxRetries := c.maxRetries()
	baseDelay := c.cfg.RetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = defaultRetryBaseDelay
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			if err := waitBackoff(ctx, backoffWithJitter(baseDelay, attempt)); err != nil {
				return nil, err
			}
		}

		res, err, retryable := c.doStreamAttempt(ctx, endpoint, payload, req.SessionID, onEvent)
		if err == nil {
			return res, nil
		}
		if !retryable || attempt == maxRetries {
			return res, err
		}
		lastErr = err
	}

	return nil, lastErr
}

func (c *OpenAIClient) maxRetries() int {
	if c.cfg.MaxRetries < 0 {
		return 0
	}
	if c.cfg.MaxRetries == 0 {
		return DefaultOpenAIMaxRetries
	}
	return c.cfg.MaxRetries
}

func (c *OpenAIClient) idleTimeout() time.Duration {
	if c.cfg.IdleTimeout <= 0 {
		return DefaultOpenAIIdleTimeout
	}
	return c.cfg.IdleTimeout
}

func (c *OpenAIClient) doStreamAttempt(
	ctx context.Context,
	endpoint string,
	payload []byte,
	sessionID string,
	onEvent func(AgentEvent),
) (*StreamResult, error, bool) {
	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed to construct HTTP request",
			Err:     err,
		}, false
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey := strings.TrimSpace(c.cfg.APIKey); apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, classifyContextError(ctx.Err()), false
		}
		return nil, &AgentError{
			Kind:    ErrorNetwork,
			Message: sanitizeErrorMessage(err.Error(), c.cfg.APIKey),
		}, true
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		agentErr, retryable := classifyHTTPError(resp.StatusCode, body, c.cfg.APIKey)
		return nil, agentErr, retryable
	}

	res, err := c.readSSEStream(ctx, cancelReq, resp.Body, sessionID, onEvent)
	return res, err, false
}

func buildChatCompletionsURL(baseURL string) (string, error) {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return "", &AgentError{
			Kind:    ErrorProtocol,
			Message: "openai base URL is required",
		}
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed, nil
	}
	return trimmed + "/chat/completions", nil
}

func backoffWithJitter(base time.Duration, attempt int) time.Duration {
	shift := attempt - 1
	if shift < 0 {
		shift = 0
	}
	delay := base
	for i := 0; i < shift; i++ {
		if delay >= maxRetryDelay/2 {
			delay = maxRetryDelay
			break
		}
		delay *= 2
	}
	if delay > maxRetryDelay {
		delay = maxRetryDelay
	}
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

func waitBackoff(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return classifyContextError(ctx.Err())
	case <-timer.C:
		return nil
	}
}
