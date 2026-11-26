package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/mcp"
)

type capturedChatRequest struct {
	Model    string                 `json:"model"`
	Stream   bool                   `json:"stream"`
	Messages []ChatMessage          `json:"messages"`
	Tools    []mcp.OpenAIToolSchema `json:"tools"`
}

func writeSSEFrames(w http.ResponseWriter, frames ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for _, frame := range frames {
		fmt.Fprintf(w, "data: %s\n\n", frame)
		if flusher != nil {
			flusher.Flush()
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func TestOpenAILoop_MultiStepToolCallsAndStreaming(t *testing.T) {
	registry := mcp.NewToolRegistry(5 * time.Second)

	var lookupCalls atomic.Int32
	if err := registry.Register(mcp.ToolDefinition{
		Name:        "lookup_file",
		Description: "Read a file by path",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			lookupCalls.Add(1)
			var req struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
			if req.Path != "app.conf" {
				return nil, fmt.Errorf("unexpected path %q", req.Path)
			}
			return map[string]string{"content": "version=42"}, nil
		},
	}); err != nil {
		t.Fatalf("register lookup_file: %v", err)
	}

	var checksumCalls atomic.Int32
	if err := registry.Register(mcp.ToolDefinition{
		Name:        "compute_checksum",
		Description: "Compute checksum for input text",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			checksumCalls.Add(1)
			var req struct {
				Input string `json:"input"`
			}
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
			if req.Input != "version=42" {
				return nil, fmt.Errorf("unexpected input %q", req.Input)
			}
			return map[string]string{"checksum": "chk-42"}, nil
		},
	}); err != nil {
		t.Fatalf("register compute_checksum: %v", err)
	}

	var step atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req capturedChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		// Verify OpenAI tool schemas from ToolRegistry are attached on every request.
		toolNames := make(map[string]bool, len(req.Tools))
		for _, tool := range req.Tools {
			if tool.Type == "function" {
				toolNames[tool.Function.Name] = true
			}
		}
		if !toolNames["lookup_file"] || !toolNames["compute_checksum"] {
			http.Error(w, fmt.Sprintf("missing expected tool schemas: %+v", req.Tools), http.StatusBadRequest)
			return
		}

		switch step.Add(1) {
		case 1:
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"lookup_file","arguments":"{\"path\":"}}]},"finish_reason":null}]}`,
				`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"app.conf\"}"}}]},"finish_reason":"tool_calls"}]}`,
			)
		case 2:
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "call_1" || !strings.Contains(fmt.Sprint(last.Content), "version=42") {
				http.Error(w, fmt.Sprintf("unexpected tool result message: %+v", last), http.StatusBadRequest)
				return
			}
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_2","type":"function","function":{"name":"compute_checksum","arguments":"{\"input\":\"version=42\"}"}}]},"finish_reason":"tool_calls"}]}`,
			)
		case 3:
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "call_2" || !strings.Contains(fmt.Sprint(last.Content), "chk-42") {
				http.Error(w, fmt.Sprintf("unexpected second tool result message: %+v", last), http.StatusBadRequest)
				return
			}
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","content":"Checksum is "},"finish_reason":null}]}`,
				`{"choices":[{"index":0,"delta":{"content":"chk-42."},"finish_reason":"stop"}]}`,
			)
		default:
			http.Error(w, "unexpected extra completion turn", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
	})
	loop := NewOpenAILoop(OpenAILoopConfig{
		Client:    client,
		Registry:  registry,
		SessionID: "sess-multi-tool",
		Model:     "gpt-4o-mini",
	})

	var streamed strings.Builder
	res, err := loop.RunTurn(context.Background(), ChatMessage{
		Role:    "user",
		Content: "Read app.conf and compute its checksum.",
	}, func(ev AgentEvent) {
		if ev.Type == EventChunk && ev.Chunk != nil {
			streamed.WriteString(ev.Chunk.Text)
		}
	})
	if err != nil {
		t.Fatalf("RunTurn returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatalf("RunTurn returned nil result")
	}
	if res.StopReason != LoopStopCompleted {
		t.Fatalf("StopReason = %q, want %q", res.StopReason, LoopStopCompleted)
	}
	if res.ToolTurns != 2 {
		t.Fatalf("ToolTurns = %d, want 2", res.ToolTurns)
	}
	if res.Content != "Checksum is chk-42." {
		t.Fatalf("Content = %q, want %q", res.Content, "Checksum is chk-42.")
	}
	if streamed.String() != "Checksum is chk-42." {
		t.Fatalf("streamed chunks = %q, want %q", streamed.String(), "Checksum is chk-42.")
	}
	if lookupCalls.Load() != 1 || checksumCalls.Load() != 1 {
		t.Fatalf("tool invocation counts = (lookup=%d, checksum=%d), want (1, 1)", lookupCalls.Load(), checksumCalls.Load())
	}

	history := loop.History()
	if len(history) < 6 {
		t.Fatalf("history length = %d, want >= 6 (user + 2*(assistant+tool) + final assistant): %+v", len(history), history)
	}
}

func TestOpenAILoop_Exceeding25ToolTurnsStopsCleanly(t *testing.T) {
	registry := mcp.NewToolRegistry(5 * time.Second)

	var toolCalls atomic.Int32
	if err := registry.Register(mcp.ToolDefinition{
		Name:        "ping",
		Description: "Return pong",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			n := toolCalls.Add(1)
			return map[string]any{"pong": n}, nil
		},
	}); err != nil {
		t.Fatalf("register ping: %v", err)
	}

	var httpCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := httpCalls.Add(1)
		if n > DefaultMaxToolTurns+2 {
			http.Error(w, "infinite loop detected", http.StatusInternalServerError)
			return
		}
		writeSSEFrames(w,
			fmt.Sprintf(`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_%d","type":"function","function":{"name":"ping","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, n),
		)
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
	})
	loop := NewOpenAILoop(OpenAILoopConfig{
		Client:    client,
		Registry:  registry,
		SessionID: "sess-max-turns",
		Model:     "gpt-4o-mini",
	})

	var statusEvents []Status
	res, err := loop.RunTurn(context.Background(), ChatMessage{
		Role:    "user",
		Content: "Keep calling ping forever.",
	}, func(ev AgentEvent) {
		if ev.Type == EventStatus && ev.Status != nil {
			statusEvents = append(statusEvents, *ev.Status)
		}
	})
	if err != nil {
		t.Fatalf("RunTurn should stop cleanly on 25-turn limit without error, got: %v", err)
	}
	if res == nil {
		t.Fatalf("RunTurn returned nil result")
	}
	if res.StopReason != LoopStopMaxTurns {
		t.Fatalf("StopReason = %q, want %q", res.StopReason, LoopStopMaxTurns)
	}
	if res.ToolTurns != DefaultMaxToolTurns {
		t.Fatalf("ToolTurns = %d, want %d", res.ToolTurns, DefaultMaxToolTurns)
	}
	if got := toolCalls.Load(); got != DefaultMaxToolTurns {
		t.Fatalf("tool invocations = %d, want %d", got, DefaultMaxToolTurns)
	}
	if got := httpCalls.Load(); got > DefaultMaxToolTurns+1 {
		t.Fatalf("HTTP calls = %d, want <= %d", got, DefaultMaxToolTurns+1)
	}

	msgLower := strings.ToLower(res.Status.Message)
	if !strings.Contains(msgLower, "25") && !strings.Contains(msgLower, "limit") && !strings.Contains(msgLower, "turn") {
		t.Fatalf("Status.Message = %q, want clear turn-limit status", res.Status.Message)
	}
	var sawLimitStatusEvent bool
	for _, st := range statusEvents {
		m := strings.ToLower(st.Message)
		if strings.Contains(m, "25") || strings.Contains(m, "limit") || strings.Contains(m, "turn") {
			sawLimitStatusEvent = true
			break
		}
	}
	if !sawLimitStatusEvent {
		t.Fatalf("expected an EventStatus reporting the 25-turn limit, got statusEvents=%+v", statusEvents)
	}
}

func TestOpenAILoop_ConsecutiveMalformedToolJSONHaltsWithProtocolError(t *testing.T) {
	registry := mcp.NewToolRegistry(5 * time.Second)

	var echoCalls atomic.Int32
	if err := registry.Register(mcp.ToolDefinition{
		Name:        "echo",
		Description: "Echo input text",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			echoCalls.Add(1)
			var req struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
			return map[string]string{"echo": req.Text}, nil
		},
	}); err != nil {
		t.Fatalf("register echo: %v", err)
	}

	// Sequence: 2 malformed -> 1 valid (must reset consecutive counter) -> 3 malformed (must halt with PROTOCOL_ERROR).
	argSequence := []string{
		`{broken json`,
		`{still broken`,
		`{"text":"reset"}`,
		`{bad 1`,
		`{bad 2`,
		`{bad 3`,
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := int(calls.Add(1)) - 1
		if idx >= len(argSequence) {
			http.Error(w, "loop failed to halt after 3 consecutive malformed tool JSON payloads", http.StatusInternalServerError)
			return
		}
		rawArgs, _ := json.Marshal(argSequence[idx])
		writeSSEFrames(w,
			fmt.Sprintf(`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_%d","type":"function","function":{"name":"echo","arguments":%s}}]},"finish_reason":"tool_calls"}]}`, idx+1, string(rawArgs)),
		)
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
	})
	loop := NewOpenAILoop(OpenAILoopConfig{
		Client:    client,
		Registry:  registry,
		SessionID: "sess-malformed-json",
		Model:     "gpt-4o-mini",
	})

	var sawProtocolEvent bool
	_, err := loop.RunTurn(context.Background(), ChatMessage{
		Role:    "user",
		Content: "Run echo.",
	}, func(ev AgentEvent) {
		if ev.Type == EventError && ev.Error != nil && ev.Error.Kind == ErrorProtocol {
			sawProtocolEvent = true
		}
	})
	if err == nil {
		t.Fatalf("expected PROTOCOL_ERROR after 3 consecutive malformed tool JSON payloads, got nil")
	}
	var agentErr *AgentError
	if !errors.As(err, &agentErr) {
		t.Fatalf("expected *AgentError, got %T (%v)", err, err)
	}
	if agentErr.Kind != ErrorProtocol {
		t.Fatalf("AgentError.Kind = %q, want %q", agentErr.Kind, ErrorProtocol)
	}
	if got := echoCalls.Load(); got != 1 {
		t.Fatalf("echo tool calls = %d, want 1 (valid call should execute and reset consecutive malformed counter)", got)
	}
	if got := calls.Load(); got != int32(len(argSequence)) {
		t.Fatalf("HTTP completion calls = %d, want %d", got, len(argSequence))
	}
	if !sawProtocolEvent {
		t.Fatalf("expected EventError with Kind=%q to be emitted", ErrorProtocol)
	}
}

func TestOpenAILoop_SerializableHistoryCheckpointResume(t *testing.T) {
	registry := mcp.NewToolRegistry(5 * time.Second)
	if err := registry.Register(mcp.ToolDefinition{
		Name:        "get_status",
		Description: "Return system status",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			return map[string]string{"state": "ready"}, nil
		},
	}); err != nil {
		t.Fatalf("register get_status: %v", err)
	}

	var calls atomic.Int32
	var resumedMessages []ChatMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req capturedChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch calls.Add(1) {
		case 1:
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_status","type":"function","function":{"name":"get_status","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
			)
		case 2:
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","content":"System is ready."},"finish_reason":"stop"}]}`,
			)
		case 3:
			resumedMessages = req.Messages
			writeSSEFrames(w,
				`{"choices":[{"index":0,"delta":{"role":"assistant","content":"The state was ready."},"finish_reason":"stop"}]}`,
			)
		default:
			http.Error(w, "unexpected extra call", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
	})

	loop1 := NewOpenAILoop(OpenAILoopConfig{
		Client:    client,
		Registry:  registry,
		SessionID: "sess-checkpoint",
		Model:     "gpt-4o-mini",
	})
	res1, err := loop1.RunTurn(context.Background(), ChatMessage{
		Role:    "user",
		Content: "Check system status.",
	}, nil)
	if err != nil {
		t.Fatalf("initial RunTurn failed: %v", err)
	}
	if res1 == nil || res1.Content != "System is ready." {
		t.Fatalf("initial result = %+v, want content=%q", res1, "System is ready.")
	}

	snapshot, err := loop1.ExportHistory()
	if err != nil {
		t.Fatalf("ExportHistory failed: %v", err)
	}
	if !json.Valid(snapshot) {
		t.Fatalf("ExportHistory returned invalid JSON: %q", string(snapshot))
	}

	loop2 := NewOpenAILoop(OpenAILoopConfig{
		Client:    client,
		Registry:  registry,
		SessionID: "sess-checkpoint",
		Model:     "gpt-4o-mini",
	})
	if err := loop2.RestoreHistory(snapshot); err != nil {
		t.Fatalf("RestoreHistory failed: %v", err)
	}

	res2, err := loop2.RunTurn(context.Background(), ChatMessage{
		Role:    "user",
		Content: "What was the state?",
	}, nil)
	if err != nil {
		t.Fatalf("resumed RunTurn failed: %v", err)
	}
	if res2 == nil || res2.Content != "The state was ready." {
		t.Fatalf("resumed result = %+v, want content=%q", res2, "The state was ready.")
	}

	// Resumed request must include the 4 prior messages (user, assistant tool_call, tool result, assistant)
	// plus the new user message.
	if len(resumedMessages) < 5 {
		t.Fatalf("resumed request messages len = %d, want >= 5: %+v", len(resumedMessages), resumedMessages)
	}
	var sawToolResult, sawPriorAssistant, sawFollowUpUser bool
	for _, msg := range resumedMessages {
		if msg.Role == "tool" && msg.ToolCallID == "call_status" {
			sawToolResult = true
		}
		if msg.Role == "assistant" && fmt.Sprint(msg.Content) == "System is ready." {
			sawPriorAssistant = true
		}
		if msg.Role == "user" && fmt.Sprint(msg.Content) == "What was the state?" {
			sawFollowUpUser = true
		}
	}
	if !sawToolResult || !sawPriorAssistant || !sawFollowUpUser {
		t.Fatalf("resumed history missing expected messages (tool=%v, priorAssistant=%v, followUp=%v): %+v",
			sawToolResult, sawPriorAssistant, sawFollowUpUser, resumedMessages)
	}
}
