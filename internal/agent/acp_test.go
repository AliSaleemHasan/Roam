package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	acpHelperEnvKey  = "GO_WANT_ACP_HELPER"
	acpHelperModeEnv = "ACP_HELPER_MODE"
	acpHelperSIDEnv  = "ACP_HELPER_EXPECTED_SID"
)

func newTestACPAdapter(t *testing.T, mode string, expectedSID string, mcpServers []MCPServerConfig) *ACPAdapter {
	t.Helper()
	t.Setenv(acpHelperEnvKey, "1")
	t.Setenv(acpHelperModeEnv, mode)
	if expectedSID != "" {
		t.Setenv(acpHelperSIDEnv, expectedSID)
	}

	return NewACPAdapter(ACPConfig{
		Agent: config.AgentSpec{
			ID:       "fake-acp",
			Protocol: config.ProtocolACP,
			Command:  os.Args[0],
			Args:     []string{"-test.run=^TestHelperProcess$"},
			EnvAllowlist: []string{
				acpHelperEnvKey,
				acpHelperModeEnv,
				acpHelperSIDEnv,
			},
		},
		MCPServers: mcpServers,
	})
}

func TestACPAdapter_HandshakeStreamsChunksAndRelaysPermissions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mcpServers := []MCPServerConfig{
		{
			Name:    "roam-mcp",
			Command: "/usr/local/bin/roam",
			Args:    []string{"mcp", "serve"},
		},
	}

	adapter := newTestACPAdapter(t, "happy", "", mcpServers)
	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID:  "sess-happy",
		WorkDir:    t.TempDir(),
		MCPServers: mcpServers,
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	defer func() {
		if stopErr := adapter.Stop(ctx, handle.SessionID); stopErr != nil {
			t.Errorf("Stop failed: %v", stopErr)
		}
	}()

	if handle.NativeSessionID != "acp-native-001" {
		t.Fatalf("NativeSessionID = %q, want %q", handle.NativeSessionID, "acp-native-001")
	}

	sendErrCh := make(chan error, 1)
	go func() {
		sendErrCh <- adapter.SendInput(ctx, handle.SessionID, Input{Text: "edit main.go"})
	}()

	var chunks []string
	var sawPermission bool

	for !(sawPermission && len(chunks) >= 2) {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for chunks and permission callback (sawPermission=%v, chunks=%q)", sawPermission, chunks)
		case ev, ok := <-handle.Events:
			if !ok {
				t.Fatalf("event channel closed early (sawPermission=%v, chunks=%q)", sawPermission, chunks)
			}
			switch ev.Type {
			case EventChunk:
				if ev.Chunk != nil {
					chunks = append(chunks, ev.Chunk.Text)
				}
			case EventPermission:
				if ev.Permission == nil {
					t.Fatal("received EventPermission with nil Permission payload")
				}
				if ev.Permission.ID == "" {
					t.Fatal("received EventPermission with empty ID")
				}
				if ev.Permission.Title != "Write main.go" {
					t.Fatalf("Permission.Title = %q, want %q", ev.Permission.Title, "Write main.go")
				}
				sawPermission = true
				if err := adapter.RespondPermission(ctx, handle.SessionID, PermissionReply{
					PermissionID: ev.Permission.ID,
					Decision:     PermissionAllow,
				}); err != nil {
					t.Fatalf("RespondPermission failed: %v", err)
				}
			case EventError:
				t.Fatalf("unexpected EventError: %+v", ev.Error)
			}
		}
	}

	select {
	case err := <-sendErrCh:
		if err != nil {
			t.Fatalf("SendInput returned error: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for SendInput to finish")
	}

	joined := strings.Join(chunks, "")
	if !strings.Contains(joined, "Checking files...") {
		t.Errorf("expected initial streamed chunk in %q", joined)
	}
	if !strings.Contains(joined, "Permission granted: allow-once") {
		t.Errorf("expected post-permission chunk confirming allow-once in %q", joined)
	}
}

func TestACPAdapter_CapturesAndResumesNativeSessionID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	workDir := t.TempDir()
	mcpServers := []MCPServerConfig{
		{
			Name:    "roam-mcp",
			Command: "/usr/local/bin/roam",
			Args:    []string{"mcp", "serve"},
		},
	}

	startAdapter := newTestACPAdapter(t, "session-new", "", mcpServers)
	started, err := startAdapter.StartSession(ctx, StartRequest{
		SessionID:  "sess-orig",
		WorkDir:    workDir,
		MCPServers: mcpServers,
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if started.NativeSessionID != "acp-native-resume-42" {
		t.Fatalf("NativeSessionID = %q, want %q", started.NativeSessionID, "acp-native-resume-42")
	}
	if err := startAdapter.Stop(ctx, started.SessionID); err != nil {
		t.Fatalf("Stop original session failed: %v", err)
	}

	resumeAdapter := newTestACPAdapter(t, "session-load", started.NativeSessionID, mcpServers)
	resumed, err := resumeAdapter.Resume(ctx, ResumeRequest{
		SessionID:       "sess-resumed",
		NativeSessionID: started.NativeSessionID,
		WorkDir:         workDir,
		MCPServers:      mcpServers,
	})
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	defer func() {
		if stopErr := resumeAdapter.Stop(ctx, resumed.SessionID); stopErr != nil {
			t.Errorf("Stop resumed session failed: %v", stopErr)
		}
	}()

	if resumed.NativeSessionID != started.NativeSessionID {
		t.Fatalf("resumed NativeSessionID = %q, want %q", resumed.NativeSessionID, started.NativeSessionID)
	}

	sendErrCh := make(chan error, 1)
	go func() {
		sendErrCh <- resumeAdapter.SendInput(ctx, resumed.SessionID, Input{Text: "continue work"})
	}()

	var gotChunk string
	for gotChunk == "" {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for resumed session chunk")
		case ev, ok := <-resumed.Events:
			if !ok {
				t.Fatal("resumed event channel closed before chunk arrived")
			}
			if ev.Type == EventChunk && ev.Chunk != nil {
				gotChunk = ev.Chunk.Text
			}
			if ev.Type == EventError {
				t.Fatalf("unexpected EventError on resumed session: %+v", ev.Error)
			}
		}
	}

	select {
	case err := <-sendErrCh:
		if err != nil {
			t.Fatalf("SendInput on resumed session failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for resumed SendInput")
	}

	wantChunk := "resumed:" + started.NativeSessionID
	if gotChunk != wantChunk {
		t.Fatalf("resumed chunk = %q, want %q", gotChunk, wantChunk)
	}
}

func TestACPAdapter_TerminatesTurnWithProtocolErrorAfterThreeMalformedFrames(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mcpServers := []MCPServerConfig{
		{
			Name:    "roam-mcp",
			Command: "/usr/local/bin/roam",
			Args:    []string{"mcp", "serve"},
		},
	}

	adapter := newTestACPAdapter(t, "malformed-frames", "", mcpServers)
	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID:  "sess-malformed",
		WorkDir:    t.TempDir(),
		MCPServers: mcpServers,
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	defer func() {
		_ = adapter.Stop(ctx, handle.SessionID)
	}()

	sendErrCh := make(chan error, 1)
	go func() {
		sendErrCh <- adapter.SendInput(ctx, handle.SessionID, Input{Text: "trigger poison frames"})
	}()

	var sawRecoveredChunk bool
	var gotProtocolError bool

	for !gotProtocolError {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for PROTOCOL_ERROR (sawRecoveredChunk=%v)", sawRecoveredChunk)
		case ev, ok := <-handle.Events:
			if !ok {
				t.Fatalf("event channel closed without PROTOCOL_ERROR (sawRecoveredChunk=%v)", sawRecoveredChunk)
			}
			switch ev.Type {
			case EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text == "recovered-after-one" {
					sawRecoveredChunk = true
				}
			case EventError:
				if ev.Error != nil && ev.Error.Kind == ErrorProtocol {
					gotProtocolError = true
				}
			case EventStatus:
				if ev.Status != nil && ev.Status.ErrorKind == ErrorProtocol {
					gotProtocolError = true
				}
			}
		}
	}

	if !sawRecoveredChunk {
		t.Fatal("expected adapter to survive a single malformed frame followed by a valid frame before failing on 3 consecutive malformed frames")
	}

	select {
	case sendErr := <-sendErrCh:
		if sendErr != nil {
			var agentErr *AgentError
			if !errors.As(sendErr, &agentErr) || agentErr.Kind != ErrorProtocol {
				t.Fatalf("SendInput returned %v, want nil or AgentError with Kind=%s", sendErr, ErrorProtocol)
			}
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for SendInput to terminate after PROTOCOL_ERROR")
	}
}

// TestHelperProcess acts as a real stdio JSON-RPC 2.0 ACP subprocess when invoked via os.Args[0].
func TestHelperProcess(t *testing.T) {
	if os.Getenv(acpHelperEnvKey) != "1" {
		return
	}
	mode := os.Getenv(acpHelperModeEnv)
	expectedSID := os.Getenv(acpHelperSIDEnv)
	if err := runFakeACPServer(os.Stdin, os.Stdout, mode, expectedSID); err != nil {
		fmt.Fprintf(os.Stderr, "fake-acp error: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

type helperRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func runFakeACPServer(r io.Reader, w io.Writer, mode string, expectedSID string) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)

	writeJSON := func(v any) error {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		data = append(data, '\n')
		_, err = w.Write(data)
		return err
	}

	writeResult := func(id json.RawMessage, result any) error {
		return writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"result":  result,
		})
	}

	writeError := func(id json.RawMessage, code int, msg string) error {
		return writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"error": map[string]any{
				"code":    code,
				"message": msg,
			},
		})
	}

	emitChunk := func(sessionID, text string) error {
		return writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"method":  "session/update",
			"params": map[string]any{
				"sessionId": sessionID,
				"update": map[string]any{
					"sessionUpdate": "agent_message_chunk",
					"content": map[string]any{
						"type": "text",
						"text": text,
					},
				},
			},
		})
	}

	var activeSessionID string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg helperRPCMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return fmt.Errorf("invalid json from client: %w", err)
		}

		switch msg.Method {
		case "initialize":
			if err := writeResult(msg.ID, map[string]any{
				"protocolVersion": 1,
				"agentCapabilities": map[string]any{
					"loadSession": true,
				},
				"agentInfo": map[string]any{
					"name":    "fake-acp",
					"version": "0.1.0",
				},
			}); err != nil {
				return err
			}

		case "session/new":
			var params struct {
				Cwd        string `json:"cwd"`
				MCPServers []struct {
					Name string `json:"name"`
				} `json:"mcpServers"`
			}
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return writeError(msg.ID, -32602, "invalid session/new params")
			}
			hasRoamMCP := false
			for _, srv := range params.MCPServers {
				if srv.Name == "roam-mcp" {
					hasRoamMCP = true
					break
				}
			}
			if !hasRoamMCP {
				return writeError(msg.ID, -32602, "missing roam-mcp in mcpServers")
			}
			switch mode {
			case "session-new":
				activeSessionID = "acp-native-resume-42"
			case "malformed-frames":
				activeSessionID = "acp-native-bad-1"
			default:
				activeSessionID = "acp-native-001"
			}
			if err := writeResult(msg.ID, map[string]any{
				"sessionId": activeSessionID,
			}); err != nil {
				return err
			}

		case "session/load":
			var params struct {
				SessionID  string `json:"sessionId"`
				Cwd        string `json:"cwd"`
				MCPServers []struct {
					Name string `json:"name"`
				} `json:"mcpServers"`
			}
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return writeError(msg.ID, -32602, "invalid session/load params")
			}
			if params.SessionID != expectedSID {
				return writeError(msg.ID, -32602, fmt.Sprintf("sessionId = %q, want %q", params.SessionID, expectedSID))
			}
			activeSessionID = params.SessionID
			if err := writeResult(msg.ID, map[string]any{}); err != nil {
				return err
			}

		case "session/prompt":
			var params struct {
				SessionID string `json:"sessionId"`
			}
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return writeError(msg.ID, -32602, "invalid session/prompt params")
			}
			if params.SessionID != activeSessionID {
				return writeError(msg.ID, -32602, fmt.Sprintf("prompt sessionId = %q, want %q", params.SessionID, activeSessionID))
			}

			switch mode {
			case "happy":
				if err := emitChunk(activeSessionID, "Checking files..."); err != nil {
					return err
				}
				permReqID := json.RawMessage("99")
				if err := writeJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      permReqID,
					"method":  "session/request_permission",
					"params": map[string]any{
						"sessionId": activeSessionID,
						"toolCall": map[string]any{
							"toolCallId": "call-1",
							"title":      "Write main.go",
							"kind":       "edit",
							"status":     "pending",
						},
						"options": []map[string]any{
							{"optionId": "allow-once", "name": "Allow", "kind": "allow_once"},
							{"optionId": "reject-once", "name": "Deny", "kind": "reject_once"},
						},
					},
				}); err != nil {
					return err
				}

				if !scanner.Scan() {
					return errors.New("eof waiting for permission response")
				}
				var permResp helperRPCMessage
				if err := json.Unmarshal(scanner.Bytes(), &permResp); err != nil {
					return fmt.Errorf("invalid permission response: %w", err)
				}
				var permResult struct {
					Outcome struct {
						Outcome  string `json:"outcome"`
						OptionID string `json:"optionId"`
					} `json:"outcome"`
				}
				if err := json.Unmarshal(permResp.Result, &permResult); err != nil {
					return fmt.Errorf("invalid permission result: %w", err)
				}
				if permResult.Outcome.Outcome != "selected" || permResult.Outcome.OptionID != "allow-once" {
					return writeError(msg.ID, -32000, fmt.Sprintf("unexpected permission outcome: %+v", permResult.Outcome))
				}
				if err := emitChunk(activeSessionID, "Permission granted: "+permResult.Outcome.OptionID); err != nil {
					return err
				}
				if err := writeResult(msg.ID, map[string]any{"stopReason": "end_turn"}); err != nil {
					return err
				}

			case "session-load":
				if err := emitChunk(activeSessionID, "resumed:"+activeSessionID); err != nil {
					return err
				}
				if err := writeResult(msg.ID, map[string]any{"stopReason": "end_turn"}); err != nil {
					return err
				}

			case "malformed-frames":
				if _, err := io.WriteString(w, "{not valid json 1\n"); err != nil {
					return err
				}
				if err := emitChunk(activeSessionID, "recovered-after-one"); err != nil {
					return err
				}
				for _, bad := range []string{
					"{broken frame 1\n",
					"<<<broken frame 2>>>\n",
					`{"unterminated":` + "\n",
				} {
					if _, err := io.WriteString(w, bad); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}

	return scanner.Err()
}
