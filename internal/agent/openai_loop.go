package agent

import (
	"context"
	"errors"
	"time"

	"github.com/AliSaleemHasan/roam/internal/mcp"
)

const (
	DefaultMaxToolTurns                     = 25
	DefaultMaxConsecutiveMalformedToolCalls = 3
	DefaultToolExecutionTimeout             = 5 * time.Minute
)

// LoopStopReason describes why an OpenAILoop turn terminated.
type LoopStopReason string

const (
	LoopStopCompleted LoopStopReason = "completed"
	LoopStopMaxTurns  LoopStopReason = "max_tool_turns"
)

// OpenAILoopConfig configures a bounded OpenAI tool-calling loop over a local MCP ToolRegistry.
type OpenAILoopConfig struct {
	Client                           *OpenAIClient
	Registry                         *mcp.ToolRegistry
	SessionID                        string
	Model                            string
	SystemPrompt                     string
	MaxToolTurns                     int
	MaxConsecutiveMalformedToolCalls int
	ToolTimeout                      time.Duration
}

// LoopResult summarizes the outcome of a single user turn through OpenAILoop.
type LoopResult struct {
	Content    string
	ToolTurns  int
	StopReason LoopStopReason
	Status     Status
}

// ConversationHistory is the JSON-serializable checkpoint representation of an OpenAILoop conversation.
type ConversationHistory struct {
	SessionID string        `json:"session_id,omitempty"`
	Model     string        `json:"model,omitempty"`
	Messages  []ChatMessage `json:"messages"`
}

// OpenAILoop drives a bounded multi-step tool-calling conversation against an OpenAI-compatible client
// and a local MCP ToolRegistry.
type OpenAILoop struct {
	cfg OpenAILoopConfig
}

// NewOpenAILoop constructs an OpenAILoop with the supplied configuration.
func NewOpenAILoop(cfg OpenAILoopConfig) *OpenAILoop {
	return &OpenAILoop{cfg: cfg}
}

// RunTurn appends userMessage to conversation history and runs bounded tool-calling turns until
// the model returns a final assistant response or hits a circuit breaker.
func (l *OpenAILoop) RunTurn(ctx context.Context, userMessage ChatMessage, onEvent func(AgentEvent)) (*LoopResult, error) {
	return nil, errors.New("not implemented")
}

// History returns a copy of the current conversation messages.
func (l *OpenAILoop) History() []ChatMessage {
	return nil
}

// ExportHistory serializes the conversation history to JSON for checkpointing or handoff.
func (l *OpenAILoop) ExportHistory() ([]byte, error) {
	return nil, errors.New("not implemented")
}

// RestoreHistory loads a previously exported JSON conversation history checkpoint.
func (l *OpenAILoop) RestoreHistory(data []byte) error {
	return errors.New("not implemented")
}
