package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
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
	cfg      OpenAILoopConfig
	mu       sync.RWMutex
	messages []ChatMessage
}

// NewOpenAILoop constructs an OpenAILoop with the supplied configuration.
func NewOpenAILoop(cfg OpenAILoopConfig) *OpenAILoop {
	if cfg.MaxToolTurns <= 0 {
		cfg.MaxToolTurns = DefaultMaxToolTurns
	}
	if cfg.MaxConsecutiveMalformedToolCalls <= 0 {
		cfg.MaxConsecutiveMalformedToolCalls = DefaultMaxConsecutiveMalformedToolCalls
	}
	if cfg.ToolTimeout <= 0 {
		cfg.ToolTimeout = DefaultToolExecutionTimeout
	}

	var initial []ChatMessage
	if strings.TrimSpace(cfg.SystemPrompt) != "" {
		initial = []ChatMessage{{
			Role:    "system",
			Content: cfg.SystemPrompt,
		}}
	}

	return &OpenAILoop{
		cfg:      cfg,
		messages: initial,
	}
}

// RunTurn appends userMessage to conversation history and runs bounded tool-calling turns until
// the model returns a final assistant response or hits a circuit breaker.
func (l *OpenAILoop) RunTurn(ctx context.Context, userMessage ChatMessage, onEvent func(AgentEvent)) (*LoopResult, error) {
	if l == nil || l.cfg.Client == nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "openai loop client is required",
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	msg := cloneMessage(userMessage)
	if strings.TrimSpace(msg.Role) == "" {
		msg.Role = "user"
	}
	l.appendMessages(msg)

	sessionID, model := l.sessionMeta()
	tools := l.toolSchemas()
	toolTurns := 0
	consecutiveMalformed := 0

	for {
		if err := ctx.Err(); err != nil {
			return nil, classifyContextError(err)
		}

		req := ChatCompletionRequest{
			SessionID: sessionID,
			Model:     model,
			Messages:  l.History(),
			Tools:     tools,
			Stream:    true,
		}

		streamRes, err := l.cfg.Client.StreamChat(ctx, req, onEvent)
		if err != nil {
			return nil, err
		}

		if len(streamRes.ToolCalls) == 0 {
			l.appendMessages(ChatMessage{
				Role:    "assistant",
				Content: streamRes.Content,
			})
			status := Status{
				State: StateCompleted,
			}
			return &LoopResult{
				Content:    streamRes.Content,
				ToolTurns:  toolTurns,
				StopReason: LoopStopCompleted,
				Status:     status,
			}, nil
		}

		if toolTurns >= l.cfg.MaxToolTurns {
			status := Status{
				State:   StateCompleted,
				Message: fmt.Sprintf("stopped after reaching maximum tool turn limit (%d)", l.cfg.MaxToolTurns),
			}
			emitEvent(onEvent, AgentEvent{
				Type:      EventStatus,
				SessionID: sessionID,
				Status:    &status,
			})
			return &LoopResult{
				Content:    streamRes.Content,
				ToolTurns:  toolTurns,
				StopReason: LoopStopMaxTurns,
				Status:     status,
			}, nil
		}

		toolMessages, nextMalformed, execErr := l.executeToolCalls(ctx, streamRes.ToolCalls, consecutiveMalformed)
		if execErr != nil {
			var agentErr *AgentError
			if errors.As(execErr, &agentErr) {
				emitEvent(onEvent, AgentEvent{
					Type:      EventError,
					SessionID: sessionID,
					Error:     agentErr,
				})
			}
			return nil, execErr
		}
		consecutiveMalformed = nextMalformed

		assistantMsg := ChatMessage{
			Role:      "assistant",
			Content:   streamRes.Content,
			ToolCalls: slices.Clone(streamRes.ToolCalls),
		}
		turnMessages := make([]ChatMessage, 0, 1+len(toolMessages))
		turnMessages = append(turnMessages, assistantMsg)
		turnMessages = append(turnMessages, toolMessages...)
		l.appendMessages(turnMessages...)

		toolTurns++
	}
}

// History returns a deep copy of the current conversation messages.
func (l *OpenAILoop) History() []ChatMessage {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return cloneMessages(l.messages)
}

// ExportHistory serializes the conversation history to JSON for checkpointing or handoff.
func (l *OpenAILoop) ExportHistory() ([]byte, error) {
	if l == nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "cannot export history from nil openai loop",
		}
	}

	l.mu.RLock()
	msgs := cloneMessages(l.messages)
	sessionID := l.cfg.SessionID
	model := l.cfg.Model
	l.mu.RUnlock()

	if msgs == nil {
		msgs = []ChatMessage{}
	}

	snapshot := ConversationHistory{
		SessionID: sessionID,
		Model:     model,
		Messages:  msgs,
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed to serialize conversation history",
			Err:     err,
		}
	}
	return data, nil
}

// RestoreHistory loads a previously exported JSON conversation history checkpoint.
func (l *OpenAILoop) RestoreHistory(data []byte) error {
	if l == nil {
		return &AgentError{
			Kind:    ErrorProtocol,
			Message: "cannot restore history into nil openai loop",
		}
	}

	var snapshot ConversationHistory
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return &AgentError{
			Kind:    ErrorProtocol,
			Message: "invalid conversation history checkpoint JSON",
			Err:     err,
		}
	}

	restored := cloneMessages(snapshot.Messages)
	if restored == nil {
		restored = []ChatMessage{}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.messages = restored
	if l.cfg.SessionID == "" && snapshot.SessionID != "" {
		l.cfg.SessionID = snapshot.SessionID
	}
	if l.cfg.Model == "" && snapshot.Model != "" {
		l.cfg.Model = snapshot.Model
	}
	return nil
}

func (l *OpenAILoop) sessionMeta() (string, string) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.cfg.SessionID, l.cfg.Model
}

func (l *OpenAILoop) toolSchemas() []any {
	if l.cfg.Registry == nil {
		return nil
	}
	openAITools := l.cfg.Registry.ListOpenAITools()
	if len(openAITools) == 0 {
		return nil
	}
	tools := make([]any, len(openAITools))
	for i, tool := range openAITools {
		tools[i] = tool
	}
	return tools
}

func (l *OpenAILoop) executeToolCalls(
	ctx context.Context,
	calls []ToolCall,
	consecutiveMalformed int,
) ([]ChatMessage, int, error) {
	results := make([]ChatMessage, 0, len(calls))

	for _, tc := range calls {
		args, parseErr := parseToolArguments(tc.Function.Arguments)
		if parseErr != nil {
			consecutiveMalformed++
			if consecutiveMalformed >= l.cfg.MaxConsecutiveMalformedToolCalls {
				return nil, consecutiveMalformed, &AgentError{
					Kind:    ErrorProtocol,
					Message: fmt.Sprintf("halted after %d consecutive malformed tool call JSON payloads", consecutiveMalformed),
					Err:     parseErr,
				}
			}
			results = append(results, ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    formatToolError(tc.Function.Name, "invalid_arguments", parseErr.Error()),
			})
			continue
		}

		consecutiveMalformed = 0

		content, err := l.executeSingleTool(ctx, tc.Function.Name, args)
		if err != nil {
			return nil, consecutiveMalformed, err
		}
		results = append(results, ChatMessage{
			Role:       "tool",
			ToolCallID: tc.ID,
			Name:       tc.Function.Name,
			Content:    content,
		})
	}

	return results, consecutiveMalformed, nil
}

func (l *OpenAILoop) executeSingleTool(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if l.cfg.Registry == nil {
		return formatToolError(name, "internal_error", "tool registry is not configured"), nil
	}

	toolCtx, cancel := context.WithTimeout(ctx, l.cfg.ToolTimeout)
	defer cancel()

	rawOut, err := l.cfg.Registry.Invoke(toolCtx, name, args)
	if err != nil {
		if ctx.Err() != nil {
			return "", classifyContextError(ctx.Err())
		}
		var toolErr *mcp.ToolError
		if errors.As(err, &toolErr) {
			return formatToolError(name, toolErr.Code, toolErr.Message), nil
		}
		return formatToolError(name, "execution_error", err.Error()), nil
	}
	return string(rawOut), nil
}

func (l *OpenAILoop) appendMessages(msgs ...ChatMessage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, msg := range msgs {
		l.messages = append(l.messages, cloneMessage(msg))
	}
}

func parseToolArguments(raw string) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return json.RawMessage(`{}`), nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		if err != nil {
			return nil, fmt.Errorf("malformed tool arguments JSON: %w", err)
		}
		return nil, errors.New("malformed tool arguments JSON: expected JSON object")
	}
	return json.RawMessage(trimmed), nil
}

func formatToolError(toolName, code, message string) string {
	if code == "" {
		code = "execution_error"
	}
	payload := struct {
		Error mcp.ToolError `json:"error"`
	}{
		Error: mcp.ToolError{
			Code:    code,
			Message: message,
			Tool:    toolName,
		},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf(`{"error":{"code":%q,"message":%q}}`, code, message)
	}
	return string(encoded)
}

func emitEvent(onEvent func(AgentEvent), ev AgentEvent) {
	if onEvent != nil {
		onEvent(ev)
	}
}

func cloneMessages(msgs []ChatMessage) []ChatMessage {
	if msgs == nil {
		return nil
	}
	out := make([]ChatMessage, len(msgs))
	for i, msg := range msgs {
		out[i] = cloneMessage(msg)
	}
	return out
}

func cloneMessage(msg ChatMessage) ChatMessage {
	return ChatMessage{
		Role:       msg.Role,
		Content:    cloneContent(msg.Content),
		ToolCalls:  slices.Clone(msg.ToolCalls),
		ToolCallID: msg.ToolCallID,
		Name:       msg.Name,
	}
}

func cloneContent(content any) any {
	switch v := content.(type) {
	case nil, string:
		return v
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return v
		}
		var cloned any
		if err := json.Unmarshal(encoded, &cloned); err != nil {
			return v
		}
		return cloned
	}
}
