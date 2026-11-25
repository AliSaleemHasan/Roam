package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrDuplicateTool    = errors.New("mcp: duplicate tool")
	ErrUnknownTool      = errors.New("mcp: unknown tool")
	ErrInvalidArguments = errors.New("mcp: invalid arguments")
	ErrTimeout          = errors.New("mcp: tool execution timeout")
)

type ToolHandler func(ctx context.Context, args json.RawMessage) (any, error)

type ToolDefinition struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Timeout     time.Duration
	Handler     ToolHandler
}

type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Tool    string `json:"tool,omitempty"`
	Err     error  `json:"-"`
}

func (e *ToolError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *ToolError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type ToolSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type OpenAIFunctionSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type OpenAIToolSchema struct {
	Type     string               `json:"type"`
	Function OpenAIFunctionSchema `json:"function"`
}

func (s ToolSchema) ToOpenAI() OpenAIToolSchema {
	return OpenAIToolSchema{}
}

type ToolRegistry struct{}

func NewToolRegistry(defaultTimeout time.Duration) *ToolRegistry {
	return &ToolRegistry{}
}

func (r *ToolRegistry) Register(def ToolDefinition) error {
	return errors.New("not implemented")
}

func (r *ToolRegistry) ListSchemas() []ToolSchema {
	return nil
}

func (r *ToolRegistry) ListOpenAITools() []OpenAIToolSchema {
	return nil
}

func (r *ToolRegistry) Invoke(ctx context.Context, name string, argsJSON json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("not implemented")
}
