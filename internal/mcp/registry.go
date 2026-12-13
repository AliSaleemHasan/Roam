package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const defaultToolTimeout = 30 * time.Second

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
	return OpenAIToolSchema{
		Type: "function",
		Function: OpenAIFunctionSchema{
			Name:        s.Name,
			Description: s.Description,
			Parameters:  cloneRawMessage(s.InputSchema),
		},
	}
}

type registeredTool struct {
	def      ToolDefinition
	required []string
}

type ToolRegistry struct {
	mu             sync.RWMutex
	defaultTimeout time.Duration
	tools          map[string]registeredTool
}

func NewToolRegistry(defaultTimeout time.Duration) *ToolRegistry {
	if defaultTimeout <= 0 {
		defaultTimeout = defaultToolTimeout
	}
	return &ToolRegistry{
		defaultTimeout: defaultTimeout,
		tools:          make(map[string]registeredTool),
	}
}

func (r *ToolRegistry) Register(def ToolDefinition) error {
	if r == nil {
		return errors.New("mcp: nil tool registry")
	}
	name := strings.TrimSpace(def.Name)
	if name == "" {
		return errors.New("mcp: tool name must not be empty")
	}
	if def.Handler == nil {
		return fmt.Errorf("mcp: tool %q handler must not be nil", name)
	}

	schema := bytes.TrimSpace(def.InputSchema)
	if len(schema) == 0 {
		schema = json.RawMessage(`{"type":"object"}`)
	}
	required, err := parseInputSchema(schema)
	if err != nil {
		return fmt.Errorf("mcp: tool %q invalid input schema: %w", name, err)
	}

	stored := def
	stored.Name = name
	stored.InputSchema = cloneRawMessage(schema)

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.tools == nil {
		r.tools = make(map[string]registeredTool)
	}
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateTool, name)
	}
	r.tools[name] = registeredTool{
		def:      stored,
		required: required,
	}
	return nil
}

func (r *ToolRegistry) ListSchemas() []ToolSchema {
	if r == nil {
		return []ToolSchema{}
	}

	r.mu.RLock()
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)

	schemas := make([]ToolSchema, 0, len(names))
	for _, name := range names {
		def := r.tools[name].def
		schemas = append(schemas, ToolSchema{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: cloneRawMessage(def.InputSchema),
		})
	}
	r.mu.RUnlock()

	return schemas
}

func (r *ToolRegistry) ListOpenAITools() []OpenAIToolSchema {
	schemas := r.ListSchemas()
	tools := make([]OpenAIToolSchema, 0, len(schemas))
	for _, s := range schemas {
		tools = append(tools, s.ToOpenAI())
	}
	return tools
}

func (r *ToolRegistry) Invoke(ctx context.Context, name string, argsJSON json.RawMessage) (json.RawMessage, error) {
	if r == nil {
		return nil, &ToolError{
			Code:    "internal_error",
			Message: "tool registry is nil",
			Tool:    name,
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	r.mu.RLock()
	entry, ok := r.tools[name]
	defaultTimeout := r.defaultTimeout
	r.mu.RUnlock()

	if !ok {
		return nil, &ToolError{
			Code:    "unknown_tool",
			Message: fmt.Sprintf("unknown tool %q", name),
			Tool:    name,
			Err:     ErrUnknownTool,
		}
	}

	normalizedArgs, err := validateToolArgs(name, argsJSON, entry.required)
	if err != nil {
		return nil, err
	}

	timeout := entry.def.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	callCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		callCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	result, callErr := invokeWithRecovery(callCtx, name, entry.def.Handler, normalizedArgs)
	if callErr != nil {
		return nil, normalizeInvokeError(callCtx, name, timeout, callErr)
	}

	out, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return nil, &ToolError{
			Code:    "marshal_error",
			Message: fmt.Sprintf("failed to marshal output for %s: %v", name, marshalErr),
			Tool:    name,
			Err:     marshalErr,
		}
	}
	return json.RawMessage(out), nil
}

func invokeWithRecovery(ctx context.Context, name string, handler ToolHandler, args json.RawMessage) (res any, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = &ToolError{
				Code:    "internal_error",
				Message: fmt.Sprintf("tool %s panicked: %v", name, rec),
				Tool:    name,
			}
		}
	}()
	return handler(ctx, args)
}

func normalizeInvokeError(callCtx context.Context, name string, timeout time.Duration, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return &ToolError{
			Code:    "timeout",
			Message: fmt.Sprintf("tool %s timed out after %s", name, timeout),
			Tool:    name,
			Err:     fmt.Errorf("%w: %w", ErrTimeout, err),
		}
	}

	var toolErr *ToolError
	if errors.As(err, &toolErr) {
		copied := *toolErr
		if copied.Tool == "" {
			copied.Tool = name
		}
		if copied.Code == "" {
			copied.Code = "execution_error"
		}
		if copied.Message == "" {
			copied.Message = err.Error()
		}
		return &copied
	}

	if errors.Is(err, ErrInvalidArguments) {
		return &ToolError{
			Code:    "invalid_arguments",
			Message: err.Error(),
			Tool:    name,
			Err:     err,
		}
	}

	return &ToolError{
		Code:    "execution_error",
		Message: err.Error(),
		Tool:    name,
		Err:     err,
	}
}

func validateToolArgs(name string, argsJSON json.RawMessage, required []string) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(argsJSON)
	if len(trimmed) == 0 {
		trimmed = json.RawMessage(`{}`)
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, &ToolError{
			Code:    "invalid_arguments",
			Message: fmt.Sprintf("invalid arguments for %s: expected JSON object", name),
			Tool:    name,
			Err:     ErrInvalidArguments,
		}
	}

	for _, field := range required {
		rawVal, exists := obj[field]
		val := bytes.TrimSpace(rawVal)
		if !exists || len(val) == 0 || bytes.Equal(val, []byte("null")) {
			return nil, &ToolError{
				Code:    "invalid_arguments",
				Message: fmt.Sprintf("invalid arguments for %s: missing required field %q", name, field),
				Tool:    name,
				Err:     ErrInvalidArguments,
			}
		}
	}

	return trimmed, nil
}

func decodeToolArgs(args json.RawMessage, dst any) error {
	if err := json.Unmarshal(args, dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidArguments, err)
	}
	return nil
}

func parseInputSchema(raw json.RawMessage) ([]string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, errors.New("input schema must be a JSON object")
	}

	rawReq, hasReq := obj["required"]
	if !hasReq || len(bytes.TrimSpace(rawReq)) == 0 || bytes.Equal(bytes.TrimSpace(rawReq), []byte("null")) {
		return nil, nil
	}

	var required []string
	if err := json.Unmarshal(rawReq, &required); err != nil {
		return nil, fmt.Errorf("required field list must be an array of strings: %w", err)
	}
	return required, nil
}

func cloneRawMessage(raw json.RawMessage) json.RawMessage {
	if raw == nil {
		return nil
	}
	out := make(json.RawMessage, len(raw))
	copy(out, raw)
	return out
}
