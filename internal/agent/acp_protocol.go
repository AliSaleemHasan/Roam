package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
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

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	result json.RawMessage
	err    error
}

type initializeParams struct {
	ProtocolVersion    int        `json:"protocolVersion"`
	ClientCapabilities struct{}   `json:"clientCapabilities"`
	ClientInfo         clientInfo `json:"clientInfo"`
}

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type initializeResult struct {
	ProtocolVersion   int `json:"protocolVersion"`
	AgentCapabilities struct {
		LoadSession         bool `json:"loadSession"`
		SessionCapabilities struct {
			Resume json.RawMessage `json:"resume"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"`
}

func (r initializeResult) sessionResumeAdvertised() bool {
	raw := bytes.TrimSpace(r.AgentCapabilities.SessionCapabilities.Resume)
	return len(raw) > 0 && raw[0] == '{'
}

type sessionNewParams struct {
	Cwd        string            `json:"cwd"`
	MCPServers []MCPServerConfig `json:"mcpServers"`
}

type sessionModelInfo struct {
	ModelID string `json:"modelId"`
	Name    string `json:"name,omitempty"`
}

type sessionModelsState struct {
	CurrentModelID  string             `json:"currentModelId,omitempty"`
	AvailableModels []sessionModelInfo `json:"availableModels,omitempty"`
}

type sessionNewResult struct {
	SessionID string              `json:"sessionId"`
	Models    *sessionModelsState `json:"models,omitempty"`
}

type sessionSetModelParams struct {
	SessionID string `json:"sessionId"`
	ModelID   string `json:"modelId"`
}

type sessionLoadParams struct {
	SessionID  string            `json:"sessionId"`
	Cwd        string            `json:"cwd"`
	MCPServers []MCPServerConfig `json:"mcpServers"`
}

type sessionResumeParams struct {
	SessionID  string            `json:"sessionId"`
	Cwd        string            `json:"cwd"`
	MCPServers []MCPServerConfig `json:"mcpServers"`
}

type promptContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type sessionPromptParams struct {
	SessionID string          `json:"sessionId"`
	Prompt    []promptContent `json:"prompt"`
}

type sessionUpdateParams struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		SessionUpdate string `json:"sessionUpdate"`
		Content       *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content,omitempty"`
	} `json:"update"`
}

type requestPermissionParams struct {
	SessionID string `json:"sessionId"`
	ToolCall  struct {
		ToolCallID string `json:"toolCallId"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
		Status     string `json:"status"`
	} `json:"toolCall"`
	Options []struct {
		OptionID string `json:"optionId"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
	} `json:"options"`
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
}

func isValidEnvelope(env *rpcEnvelope) bool {
	if env.JSONRPC != "2.0" {
		return false
	}
	hasID := len(bytes.TrimSpace(env.ID)) > 0
	return env.Method != "" || hasID
}

func normalizeRPCID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if unquoted, err := strconv.Unquote(trimmed); err == nil {
		return unquoted
	}
	return trimmed
}

func mapRPCError(rpcErr *rpcError) *AgentError {
	lower := strings.ToLower(rpcErr.Message)
	kind := ErrorProtocol
	switch {
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "429"):
		kind = ErrorRateLimited
	case strings.Contains(lower, "token") && strings.Contains(lower, "limit"):
		kind = ErrorTokenLimit
	case strings.Contains(lower, "auth") || strings.Contains(lower, "unauthorized"):
		kind = ErrorAuth
	}
	return &AgentError{
		Kind:    kind,
		Message: fmt.Sprintf("json-rpc error %d: %s", rpcErr.Code, rpcErr.Message),
	}
}

func resolvePermissionOutcome(reply PermissionReply, options []PermissionOption) (permissionOutcome, error) {
	if reply.OptionID != "" {
		return permissionOutcome{Outcome: "selected", OptionID: reply.OptionID}, nil
	}

	switch reply.Decision {
	case PermissionAllow:
		if optID, ok := findPermissionOption(options, "allow_once", "allow"); ok {
			return permissionOutcome{Outcome: "selected", OptionID: optID}, nil
		}
		return permissionOutcome{}, &AgentError{Kind: ErrorProtocol, Message: "no allow option available for permission request"}
	case PermissionDeny:
		if optID, ok := findPermissionOption(options, "reject_once", "reject"); ok {
			return permissionOutcome{Outcome: "selected", OptionID: optID}, nil
		}
		return permissionOutcome{Outcome: "cancelled"}, nil
	default:
		return permissionOutcome{}, &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unsupported permission decision %q", reply.Decision)}
	}
}

func findPermissionOption(options []PermissionOption, preferredKind, kindPrefix string) (string, bool) {
	for _, opt := range options {
		if opt.Kind == preferredKind {
			return opt.OptionID, true
		}
	}
	for _, opt := range options {
		if strings.HasPrefix(opt.Kind, kindPrefix) {
			return opt.OptionID, true
		}
	}
	for _, opt := range options {
		if strings.Contains(strings.ToLower(opt.OptionID), kindPrefix) {
			return opt.OptionID, true
		}
	}
	return "", false
}

func mergeMCPServers(base, override []MCPServerConfig) []MCPServerConfig {
	merged := make([]MCPServerConfig, 0, len(base)+len(override))
	seen := make(map[string]int, len(base)+len(override))

	appendServer := func(srv MCPServerConfig) {
		if idx, exists := seen[srv.Name]; exists && srv.Name != "" {
			merged[idx] = srv
			return
		}
		if srv.Name != "" {
			seen[srv.Name] = len(merged)
		}
		merged = append(merged, srv)
	}

	for _, srv := range base {
		appendServer(srv)
	}
	for _, srv := range override {
		appendServer(srv)
	}
	return merged
}
