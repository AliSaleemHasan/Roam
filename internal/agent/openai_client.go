package agent

import (
	"context"
	"errors"
	"net/http"
	"time"
)

const (
	DefaultOpenAIConnectTimeout = 15 * time.Second
	DefaultOpenAIIdleTimeout    = 90 * time.Second
	DefaultOpenAIMaxRetries     = 2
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
	cfg OpenAIClientConfig
}

// NewOpenAIClient creates an OpenAIClient with the supplied configuration.
func NewOpenAIClient(cfg OpenAIClientConfig) *OpenAIClient {
	return &OpenAIClient{cfg: cfg}
}

// StreamChat executes a streaming chat completion request and emits normalized AgentEvents.
func (c *OpenAIClient) StreamChat(ctx context.Context, req ChatCompletionRequest, onEvent func(AgentEvent)) (*StreamResult, error) {
	return nil, errors.New("not implemented")
}
