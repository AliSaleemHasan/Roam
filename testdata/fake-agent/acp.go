package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	acpProtocolVersion = 1
	maxACPFrameBytes   = 4 << 20
	defaultACPSession  = "fake-acp-session-1"
)

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResultResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
}

type rpcErrorResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcError        `json:"error"`
}

type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcServerRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type initializeResult struct {
	ProtocolVersion   int               `json:"protocolVersion"`
	AgentCapabilities agentCapabilities `json:"agentCapabilities"`
}

type agentCapabilities struct {
	LoadSession bool `json:"loadSession"`
}

type sessionNewParams struct {
	Cwd string `json:"cwd"`
}

type sessionNewResult struct {
	SessionID string `json:"sessionId"`
}

type sessionLoadParams struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
}

type sessionPromptParams struct {
	SessionID string `json:"sessionId"`
	Prompt    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"prompt"`
}

type sessionUpdateParams struct {
	SessionID string        `json:"sessionId"`
	Update    sessionUpdate `json:"update"`
}

type sessionUpdate struct {
	SessionUpdate string               `json:"sessionUpdate"`
	Content       *sessionChunkContent `json:"content,omitempty"`
}

type sessionChunkContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type showCodeBlobParams struct {
	SessionID string `json:"sessionId"`
	Title     string `json:"title"`
	Language  string `json:"language"`
	Content   string `json:"content"`
}

type requestPermissionParams struct {
	SessionID string             `json:"sessionId"`
	ToolCall  permissionToolCall `json:"toolCall"`
	Options   []permissionOption `json:"options"`
}

type permissionToolCall struct {
	ToolCallID string `json:"toolCallId"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
}

type permissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

type permissionResult struct {
	Outcome struct {
		Outcome  string `json:"outcome"`
		OptionID string `json:"optionId"`
	} `json:"outcome"`
}

type acpServer struct {
	cfg         agentConfig
	scanner     *bufio.Scanner
	out         io.Writer
	sessionID   string
	workDir     string
	resumed     bool
	nextReqID   int64
	promptCount int
}

func runACP(cfg agentConfig, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), maxACPFrameBytes)

	srv := &acpServer{
		cfg:       cfg,
		scanner:   scanner,
		out:       out,
		nextReqID: 100,
	}
	return srv.serve()
}

func (s *acpServer) serve() error {
	for s.scanner.Scan() {
		line := bytes.TrimSpace(s.scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var env rpcEnvelope
		if err := json.Unmarshal(line, &env); err != nil {
			continue
		}
		if env.Method == "" {
			continue
		}

		if err := s.handleRequest(&env); err != nil {
			return err
		}
	}
	return s.scanner.Err()
}

func (s *acpServer) handleRequest(env *rpcEnvelope) error {
	switch env.Method {
	case "initialize":
		return s.writeResult(env.ID, initializeResult{
			ProtocolVersion: acpProtocolVersion,
			AgentCapabilities: agentCapabilities{
				LoadSession: true,
			},
		})
	case "session/new":
		return s.handleSessionNew(env)
	case "session/load":
		return s.handleSessionLoad(env)
	case "session/prompt":
		return s.handleSessionPrompt(env)
	default:
		if len(bytes.TrimSpace(env.ID)) > 0 {
			return s.writeError(env.ID, -32601, fmt.Sprintf("method not found: %s", env.Method))
		}
		return nil
	}
}

func (s *acpServer) handleSessionNew(env *rpcEnvelope) error {
	var params sessionNewParams
	if len(env.Params) > 0 {
		if err := json.Unmarshal(env.Params, &params); err != nil {
			return s.writeError(env.ID, -32602, fmt.Sprintf("invalid session/new params: %v", err))
		}
	}

	s.workDir = params.Cwd
	s.sessionID = defaultACPSession
	if s.cfg.resumeID != "" {
		s.sessionID = s.cfg.resumeID
	}
	s.resumed = false

	return s.writeResult(env.ID, sessionNewResult{SessionID: s.sessionID})
}

func (s *acpServer) handleSessionLoad(env *rpcEnvelope) error {
	var params sessionLoadParams
	if err := json.Unmarshal(env.Params, &params); err != nil {
		return s.writeError(env.ID, -32602, fmt.Sprintf("invalid session/load params: %v", err))
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return s.writeError(env.ID, -32602, "sessionId is required")
	}
	if s.cfg.resumeID != "" && params.SessionID != s.cfg.resumeID {
		return s.writeError(env.ID, -32602, fmt.Sprintf("unexpected resume sessionId %q, want %q", params.SessionID, s.cfg.resumeID))
	}

	s.sessionID = params.SessionID
	s.workDir = params.Cwd
	s.resumed = true

	return s.writeResult(env.ID, sessionNewResult{SessionID: s.sessionID})
}

func (s *acpServer) handleSessionPrompt(env *rpcEnvelope) error {
	var params sessionPromptParams
	if len(env.Params) > 0 {
		if err := json.Unmarshal(env.Params, &params); err != nil {
			return s.writeError(env.ID, -32602, fmt.Sprintf("invalid session/prompt params: %v", err))
		}
	}

	s.promptCount++
	sessionID := s.sessionID
	if sessionID == "" {
		sessionID = params.SessionID
	}

	startText := "Planning deterministic workspace edit."
	if s.resumed {
		startText = fmt.Sprintf("Resumed session %s; continuing deterministic edit.", sessionID)
	}
	if err := s.emitChunk(sessionID, startText); err != nil {
		return err
	}

	if err := s.writeFrame(rpcNotification{
		JSONRPC: "2.0",
		Method:  "ui.show_code_blob",
		Params: showCodeBlobParams{
			SessionID: sessionID,
			Title:     "README.md",
			Language:  "markdown",
			Content:   "fake-agent edit (acp)\n",
		},
	}); err != nil {
		return err
	}

	approved, eof, err := s.requestPermission(sessionID)
	if err != nil {
		return err
	}
	if eof {
		return nil
	}
	if !approved {
		if err := s.emitChunk(sessionID, "Permission denied; skipped edit."); err != nil {
			return err
		}
		return s.writeResult(env.ID, map[string]string{"stopReason": "cancelled"})
	}

	marker := fmt.Sprintf("acp-%d", s.promptCount)
	if err := applyDeterministicEdits(s.workDir, marker); err != nil {
		return s.writeError(env.ID, -32000, err.Error())
	}

	switch s.cfg.failAfterEdit {
	case failTokenLimit:
		return s.writeError(env.ID, -32001, "TOKEN_LIMIT: context token limit exceeded")
	case failCrash:
		return &exitCodeError{code: 137, message: "simulated crash after edit"}
	}

	if err := s.emitChunk(sessionID, "Applied deterministic edit."); err != nil {
		return err
	}
	return s.writeResult(env.ID, map[string]string{"stopReason": "end_turn"})
}

func (s *acpServer) emitChunk(sessionID, text string) error {
	return s.writeFrame(rpcNotification{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params: sessionUpdateParams{
			SessionID: sessionID,
			Update: sessionUpdate{
				SessionUpdate: "agent_message_chunk",
				Content: &sessionChunkContent{
					Type: "text",
					Text: text,
				},
			},
		},
	})
}

func (s *acpServer) requestPermission(sessionID string) (approved bool, eof bool, err error) {
	s.nextReqID++
	reqID := s.nextReqID
	reqIDStr := strconv.FormatInt(reqID, 10)

	if err := s.writeFrame(rpcServerRequest{
		JSONRPC: "2.0",
		ID:      reqID,
		Method:  "session/request_permission",
		Params: requestPermissionParams{
			SessionID: sessionID,
			ToolCall: permissionToolCall{
				ToolCallID: fmt.Sprintf("tc-edit-%d", s.promptCount),
				Title:      "Apply deterministic workspace edit",
				Kind:       "edit",
				Status:     "pending",
			},
			Options: []permissionOption{
				{OptionID: "allow_once", Name: "Allow once", Kind: "allow_once"},
				{OptionID: "reject_once", Name: "Reject once", Kind: "reject_once"},
			},
		},
	}); err != nil {
		return false, false, err
	}

	for s.scanner.Scan() {
		line := bytes.TrimSpace(s.scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var resp rpcEnvelope
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}
		if resp.Method != "" || normalizeRPCID(resp.ID) != reqIDStr {
			continue
		}
		if resp.Error != nil {
			return false, false, nil
		}
		var result permissionResult
		if err := json.Unmarshal(resp.Result, &result); err != nil {
			return false, false, nil
		}
		if result.Outcome.Outcome == "selected" && strings.HasPrefix(result.Outcome.OptionID, "allow") {
			return true, false, nil
		}
		return false, false, nil
	}

	if err := s.scanner.Err(); err != nil {
		return false, false, err
	}
	return false, true, nil
}

func (s *acpServer) writeResult(id json.RawMessage, result any) error {
	return s.writeFrame(rpcResultResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func (s *acpServer) writeError(id json.RawMessage, code int, message string) error {
	return s.writeFrame(rpcErrorResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: rpcError{
			Code:    code,
			Message: message,
		},
	})
}

func (s *acpServer) writeFrame(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = s.out.Write(data)
	return err
}

func normalizeRPCID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if unquoted, err := strconv.Unquote(trimmed); err == nil {
		return unquoted
	}
	return trimmed
}
