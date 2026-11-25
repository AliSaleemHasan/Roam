package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
)

const (
	mcpProtocolVersion = "2024-11-05"
	mcpServerName      = "roam-mcp"
	mcpServerVersion   = "0.1.0"

	maxRPCMessageBytes = 4 << 20

	rpcErrParse          = -32700
	rpcErrInvalidRequest = -32600
	rpcErrMethodNotFound = -32601
	rpcErrInvalidParams  = -32602
	rpcErrInternal       = -32603
	rpcErrToolExecution  = -32000
)

type Server struct {
	registry *ToolRegistry
}

func NewServer(registry *ToolRegistry) *Server {
	return &Server{registry: registry}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type initializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    serverCapabilities `json:"capabilities"`
	ServerInfo      serverInfo         `json:"serverInfo"`
}

type serverCapabilities struct {
	Tools map[string]any `json:"tools"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type listToolsResult struct {
	Tools []ToolSchema `json:"tools"`
}

type callToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callToolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError"`
}

func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	if s == nil || s.registry == nil {
		return errors.New("mcp: server registry is nil")
	}
	if r == nil || w == nil {
		return errors.New("mcp: stdio reader and writer must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxRPCMessageBytes)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return nil
		}

		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		resp, shouldReply := s.handleMessage(ctx, line)
		if !shouldReply {
			continue
		}
		if err := writeRPCResponse(w, resp); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, bufio.ErrTooLong) {
			_ = writeRPCResponse(w, rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error: &rpcError{
					Code:    rpcErrInvalidRequest,
					Message: fmt.Sprintf("request exceeds maximum size of %d bytes", maxRPCMessageBytes),
				},
			})
		}
		return err
	}
	return nil
}

func (s *Server) ServeUnix(ctx context.Context, socketPath string) error {
	if s == nil || s.registry == nil {
		return errors.New("mcp: server registry is nil")
	}
	if strings.TrimSpace(socketPath) == "" {
		return errors.New("mcp: unix socket path must not be empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if fi, err := os.Lstat(socketPath); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("mcp: path %q exists and is not a unix socket", socketPath)
		}
		if err := os.Remove(socketPath); err != nil {
			return fmt.Errorf("mcp: remove stale unix socket %q: %w", socketPath, err)
		}
	}

	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("mcp: listen unix %q: %w", socketPath, err)
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(socketPath)
		return fmt.Errorf("mcp: chmod unix socket %q: %w", socketPath, err)
	}

	var (
		mu          sync.Mutex
		activeConns = make(map[net.Conn]struct{})
		wg          sync.WaitGroup
	)
	closeActiveConns := func() {
		mu.Lock()
		for conn := range activeConns {
			_ = conn.Close()
		}
		mu.Unlock()
	}

	connCtx, connCancel := context.WithCancel(ctx)
	stopCh := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			connCancel()
			_ = ln.Close()
			closeActiveConns()
		case <-stopCh:
		}
	}()

	defer func() {
		connCancel()
		close(stopCh)
		_ = ln.Close()
		closeActiveConns()
		wg.Wait()
		_ = os.Remove(socketPath)
	}()

	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			if ctx.Err() != nil || errors.Is(acceptErr, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("mcp: accept unix connection: %w", acceptErr)
		}

		mu.Lock()
		if connCtx.Err() != nil {
			mu.Unlock()
			_ = conn.Close()
			return nil
		}
		activeConns[conn] = struct{}{}
		mu.Unlock()

		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			defer func() {
				mu.Lock()
				delete(activeConns, c)
				mu.Unlock()
				_ = c.Close()
			}()
			_ = s.ServeStdio(connCtx, c, c)
		}(conn)
	}
}

func (s *Server) handleMessage(ctx context.Context, raw []byte) (rpcResponse, bool) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error: &rpcError{
				Code:    rpcErrParse,
				Message: fmt.Sprintf("parse error: %v", err),
			},
		}, true
	}

	hasID := len(bytes.TrimSpace(req.ID)) > 0
	id := req.ID
	if !hasID {
		id = json.RawMessage("null")
	}

	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error: &rpcError{
				Code:    rpcErrInvalidRequest,
				Message: "invalid JSON-RPC 2.0 request",
			},
		}, true
	}

	switch req.Method {
	case "notifications/initialized":
		if !hasID {
			return rpcResponse{}, false
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result:  map[string]any{},
		}, true

	case "ping":
		if !hasID {
			return rpcResponse{}, false
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result:  map[string]any{},
		}, true

	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result: initializeResult{
				ProtocolVersion: mcpProtocolVersion,
				Capabilities: serverCapabilities{
					Tools: map[string]any{},
				},
				ServerInfo: serverInfo{
					Name:    mcpServerName,
					Version: mcpServerVersion,
				},
			},
		}, true

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result: listToolsResult{
				Tools: s.registry.ListSchemas(),
			},
		}, true

	case "tools/call":
		return s.handleToolCall(ctx, id, req.Params), true

	default:
		if !hasID {
			return rpcResponse{}, false
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error: &rpcError{
				Code:    rpcErrMethodNotFound,
				Message: fmt.Sprintf("method not found: %s", req.Method),
			},
		}, true
	}
}

func (s *Server) handleToolCall(ctx context.Context, id json.RawMessage, rawParams json.RawMessage) rpcResponse {
	trimmed := bytes.TrimSpace(rawParams)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error: &rpcError{
				Code:    rpcErrInvalidParams,
				Message: "invalid params: expected JSON object",
			},
		}
	}

	var params callToolParams
	if err := json.Unmarshal(trimmed, &params); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error: &rpcError{
				Code:    rpcErrInvalidParams,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}

	if strings.TrimSpace(params.Name) == "" {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error: &rpcError{
				Code:    rpcErrInvalidParams,
				Message: "invalid params: tool name is required",
			},
		}
	}

	out, err := s.registry.Invoke(ctx, params.Name, params.Arguments)
	if err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error:   toolErrorToRPCError(err),
		}
	}

	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: callToolResult{
			Content: []toolContent{
				{
					Type: "text",
					Text: string(out),
				},
			},
			IsError: false,
		},
	}
}

func toolErrorToRPCError(err error) *rpcError {
	code := rpcErrToolExecution
	switch {
	case errors.Is(err, ErrUnknownTool):
		code = rpcErrMethodNotFound
	case errors.Is(err, ErrInvalidArguments):
		code = rpcErrInvalidParams
	case errors.Is(err, ErrTimeout):
		code = rpcErrToolExecution
	}

	var toolErr *ToolError
	if errors.As(err, &toolErr) {
		return &rpcError{
			Code:    code,
			Message: toolErr.Message,
			Data:    toolErr,
		}
	}

	return &rpcError{
		Code:    code,
		Message: err.Error(),
	}
}

func writeRPCResponse(w io.Writer, resp rpcResponse) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	_, err = w.Write(payload)
	return err
}
