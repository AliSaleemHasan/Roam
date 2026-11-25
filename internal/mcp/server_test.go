package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func newTestServerRegistry(t *testing.T) *ToolRegistry {
	t.Helper()
	reg := NewToolRegistry(5 * time.Second)
	err := reg.Register(ToolDefinition{
		Name:        "demo.echo",
		Description: "Echoes a message",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"msg":{"type":"string"}},"required":["msg"]}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				Msg string `json:"msg"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return nil, err
			}
			return map[string]string{"echo": in.Msg}, nil
		},
	})
	if err != nil {
		t.Fatalf("register demo.echo: %v", err)
	}
	return reg
}

func TestServer_Stdio_InitializeListAndCall(t *testing.T) {
	reg := newTestServerRegistry(t)
	srv := NewServer(reg)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"demo.echo","arguments":{"msg":"hello"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses, got %d: %s", len(lines), out.String())
	}

	// 1. initialize
	var initResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatalf("unmarshal init response: %v", err)
	}
	if initResp.JSONRPC != "2.0" || initResp.Error != nil {
		t.Fatalf("unexpected init response: %+v", initResp)
	}
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(initResp.Result, &initResult); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}
	if initResult.ProtocolVersion == "" || initResult.ServerInfo.Name == "" {
		t.Errorf("incomplete initialize result: %+v", initResult)
	}

	// 2. tools/list
	var listResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("unmarshal tools/list response: %v", err)
	}
	if listResp.Error != nil {
		t.Fatalf("tools/list returned error: %+v", listResp.Error)
	}
	var listResult struct {
		Tools []ToolSchema `json:"tools"`
	}
	if err := json.Unmarshal(listResp.Result, &listResult); err != nil {
		t.Fatalf("unmarshal tools/list result: %v", err)
	}
	if len(listResult.Tools) != 1 || listResult.Tools[0].Name != "demo.echo" {
		t.Errorf("unexpected tools/list result: %+v", listResult.Tools)
	}

	// 3. tools/call
	var callResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[2]), &callResp); err != nil {
		t.Fatalf("unmarshal tools/call response: %v", err)
	}
	if callResp.Error != nil {
		t.Fatalf("tools/call returned error: %+v", callResp.Error)
	}
	var callResult struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(callResp.Result, &callResult); err != nil {
		t.Fatalf("unmarshal tools/call result: %v", err)
	}
	if callResult.IsError || len(callResult.Content) != 1 || callResult.Content[0].Type != "text" {
		t.Fatalf("unexpected tools/call result: %+v", callResult)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(callResult.Content[0].Text), &payload); err != nil {
		t.Fatalf("tool call text is not valid JSON: %v", err)
	}
	if payload["echo"] != "hello" {
		t.Errorf("expected echo == hello, got %+v", payload)
	}
}

func TestServer_Stdio_ErrorsWithoutPanic(t *testing.T) {
	reg := newTestServerRegistry(t)
	srv := NewServer(reg)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"unknown/method","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"missing.tool","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":"not-an-object"}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC error responses, got %d: %s", len(lines), out.String())
	}

	for i, line := range lines {
		var resp jsonRPCResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("response[%d] invalid JSON: %v", i, err)
		}
		if resp.JSONRPC != "2.0" {
			t.Errorf("response[%d] jsonrpc = %q, want 2.0", i, resp.JSONRPC)
		}
		if resp.Error == nil {
			t.Errorf("response[%d] expected JSON-RPC error, got result=%s", i, string(resp.Result))
			continue
		}
		if resp.Error.Code == 0 || resp.Error.Message == "" {
			t.Errorf("response[%d] incomplete error object: %+v", i, resp.Error)
		}
	}
}

func TestServer_ServeUnix_RoundTrip(t *testing.T) {
	reg := newTestServerRegistry(t)
	srv := NewServer(reg)

	sockPath := filepath.Join(t.TempDir(), "mcp.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ServeUnix(ctx, sockPath)
	}()

	var conn net.Conn
	var dialErr error
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr = net.Dial("unix", sockPath)
		if dialErr == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if dialErr != nil {
		select {
		case srvErr := <-errCh:
			t.Fatalf("ServeUnix exited early: %v (dial err: %v)", srvErr, dialErr)
		default:
			t.Fatalf("failed to dial unix socket %s: %v", sockPath, dialErr)
		}
	}
	defer conn.Close()

	_, err := conn.Write([]byte(`{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}` + "\n"))
	if err != nil {
		t.Fatalf("write to unix socket: %v", err)
	}

	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read from unix socket: %v", err)
	}

	var resp jsonRPCResponse
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		t.Fatalf("unmarshal unix response: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("unix tools/list returned error: %+v", resp.Error)
	}
	var listResult struct {
		Tools []ToolSchema `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &listResult); err != nil {
		t.Fatalf("unmarshal unix tools/list result: %v", err)
	}
	if len(listResult.Tools) != 1 || listResult.Tools[0].Name != "demo.echo" {
		t.Errorf("unexpected unix tools/list result: %+v", listResult.Tools)
	}

	cancel()
	select {
	case srvErr := <-errCh:
		if srvErr != nil {
			t.Errorf("ServeUnix returned error on shutdown: %v", srvErr)
		}
	case <-time.After(2 * time.Second):
		t.Error("ServeUnix did not shut down after context cancellation")
	}
}
