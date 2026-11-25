package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestToolRegistry_ListSchemas_MCPAndOpenAI(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)

	err := reg.Register(ToolDefinition{
		Name:        "zeta.tool",
		Description: "Zeta description",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			return map[string]string{"ok": "yes"}, nil
		},
	})
	if err != nil {
		t.Fatalf("register zeta.tool: %v", err)
	}

	err = reg.Register(ToolDefinition{
		Name:        "alpha.tool",
		Description: "Alpha description",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"limit":{"type":"integer"}}}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			return map[string]string{"ok": "yes"}, nil
		},
	})
	if err != nil {
		t.Fatalf("register alpha.tool: %v", err)
	}

	schemas := reg.ListSchemas()
	if len(schemas) != 2 {
		t.Fatalf("expected 2 schemas, got %d", len(schemas))
	}
	if schemas[0].Name != "alpha.tool" || schemas[1].Name != "zeta.tool" {
		t.Fatalf("expected sorted schemas [alpha.tool, zeta.tool], got [%s, %s]", schemas[0].Name, schemas[1].Name)
	}

	// Verify MCP tools/list JSON wire shape: name, description, inputSchema.
	rawMCP, err := json.Marshal(schemas[1])
	if err != nil {
		t.Fatalf("marshal MCP schema: %v", err)
	}
	var mcpObj map[string]json.RawMessage
	if err := json.Unmarshal(rawMCP, &mcpObj); err != nil {
		t.Fatalf("unmarshal MCP schema: %v", err)
	}
	for _, key := range []string{"name", "description", "inputSchema"} {
		if _, ok := mcpObj[key]; !ok {
			t.Errorf("MCP schema missing key %q: %s", key, string(rawMCP))
		}
	}
	var inputSchema map[string]any
	if err := json.Unmarshal(mcpObj["inputSchema"], &inputSchema); err != nil {
		t.Fatalf("inputSchema is not valid JSON object: %v", err)
	}
	if inputSchema["type"] != "object" {
		t.Errorf("expected inputSchema.type == object, got %v", inputSchema["type"])
	}

	// Verify OpenAI tools payload shape: type: "function", function: {name, description, parameters}.
	openAITools := reg.ListOpenAITools()
	if len(openAITools) != 2 {
		t.Fatalf("expected 2 OpenAI tools, got %d", len(openAITools))
	}
	rawOAI, err := json.Marshal(openAITools[1])
	if err != nil {
		t.Fatalf("marshal OpenAI tool: %v", err)
	}
	var oaiPayload struct {
		Type     string `json:"type"`
		Function struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(rawOAI, &oaiPayload); err != nil {
		t.Fatalf("unmarshal OpenAI tool: %v", err)
	}
	if oaiPayload.Type != "function" {
		t.Errorf("expected OpenAI type 'function', got %q", oaiPayload.Type)
	}
	if oaiPayload.Function.Name != "zeta.tool" || oaiPayload.Function.Description != "Zeta description" {
		t.Errorf("unexpected OpenAI function metadata: %+v", oaiPayload.Function)
	}
	var params map[string]any
	if err := json.Unmarshal(oaiPayload.Function.Parameters, &params); err != nil {
		t.Fatalf("OpenAI parameters not valid JSON object: %v", err)
	}
	if params["type"] != "object" {
		t.Errorf("expected OpenAI parameters.type == object, got %v", params["type"])
	}
}

func TestToolRegistry_Register_RejectsDuplicate(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	def := ToolDefinition{
		Name:        "dup.tool",
		Description: "Duplicate test",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			return nil, nil
		},
	}

	if err := reg.Register(def); err != nil {
		t.Fatalf("first register failed: %v", err)
	}
	err := reg.Register(def)
	if err == nil {
		t.Fatal("expected duplicate registration to fail, got nil")
	}
	if !errors.Is(err, ErrDuplicateTool) {
		t.Errorf("expected error wrapping ErrDuplicateTool, got %v", err)
	}
}

func TestToolRegistry_Invoke_Success(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	err := reg.Register(ToolDefinition{
		Name:        "math.add",
		Description: "Add two numbers",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"integer"}},"required":["a","b"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				A int `json:"a"`
				B int `json:"b"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return nil, err
			}
			return map[string]int{"sum": in.A + in.B}, nil
		},
	})
	if err != nil {
		t.Fatalf("register math.add: %v", err)
	}

	out, err := reg.Invoke(context.Background(), "math.add", json.RawMessage(`{"a":3,"b":4}`))
	if err != nil {
		t.Fatalf("invoke math.add: %v", err)
	}
	var res struct {
		Sum int `json:"sum"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if res.Sum != 7 {
		t.Fatalf("expected sum 7, got %d", res.Sum)
	}
}

func TestToolRegistry_Invoke_UnknownTool(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)

	_, err := reg.Invoke(context.Background(), "does.not.exist", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for unknown tool, got nil")
	}
	if !errors.Is(err, ErrUnknownTool) {
		t.Errorf("expected ErrUnknownTool, got %v", err)
	}
	var toolErr *ToolError
	if !errors.As(err, &toolErr) {
		t.Fatalf("expected *ToolError, got %T (%v)", err, err)
	}
	if toolErr.Code == "" || toolErr.Message == "" {
		t.Errorf("expected structured ToolError with code and message, got %+v", toolErr)
	}
	b, marshalErr := json.Marshal(toolErr)
	if marshalErr != nil || !json.Valid(b) {
		t.Errorf("ToolError must marshal to valid JSON: err=%v raw=%s", marshalErr, string(b))
	}
}

func TestToolRegistry_Invoke_InvalidArguments(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	err := reg.Register(ToolDefinition{
		Name:        "file.read",
		Description: "Read a file",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			return map[string]string{"ok": "yes"}, nil
		},
	})
	if err != nil {
		t.Fatalf("register file.read: %v", err)
	}

	cases := []struct {
		name string
		args json.RawMessage
	}{
		{name: "malformed_json", args: json.RawMessage(`{"path":`)},
		{name: "non_object_json", args: json.RawMessage(`["a","b"]`)},
		{name: "missing_required", args: json.RawMessage(`{}`)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := reg.Invoke(context.Background(), "file.read", tc.args)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !errors.Is(err, ErrInvalidArguments) {
				t.Errorf("expected ErrInvalidArguments, got %v", err)
			}
			var toolErr *ToolError
			if !errors.As(err, &toolErr) {
				t.Fatalf("expected *ToolError, got %T (%v)", err, err)
			}
			if toolErr.Code == "" || toolErr.Message == "" {
				t.Errorf("expected non-empty ToolError code/message, got %+v", toolErr)
			}
		})
	}
}

func TestToolRegistry_Invoke_EnforcesPerToolTimeout(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	canceled := make(chan struct{}, 1)

	err := reg.Register(ToolDefinition{
		Name:        "slow.op",
		Description: "Blocks until context expires",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Timeout:     40 * time.Millisecond,
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			<-ctx.Done()
			canceled <- struct{}{}
			return nil, ctx.Err()
		},
	})
	if err != nil {
		t.Fatalf("register slow.op: %v", err)
	}

	start := time.Now()
	_, err = reg.Invoke(context.Background(), "slow.op", json.RawMessage(`{}`))
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("expected ErrTimeout, got %v", err)
	}
	var toolErr *ToolError
	if !errors.As(err, &toolErr) {
		t.Fatalf("expected *ToolError, got %T (%v)", err, err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("tool timeout took too long: %v", elapsed)
	}
	select {
	case <-canceled:
	case <-time.After(500 * time.Millisecond):
		t.Error("handler context was not canceled on timeout")
	}
}
