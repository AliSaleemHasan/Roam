package agent

import (
	"context"
	"fmt"
)

// ErrorKind classifies normalized failures emitted by AgentProvider adapters.
type ErrorKind string

const (
	ErrorProtocol     ErrorKind = "PROTOCOL_ERROR"
	ErrorTokenLimit   ErrorKind = "TOKEN_LIMIT"
	ErrorRateLimited  ErrorKind = "RATE_LIMITED_429"
	ErrorAuth         ErrorKind = "AUTH_ERROR"
	ErrorNetwork      ErrorKind = "NETWORK_ERROR"
	ErrorProcessCrash          ErrorKind = "PROCESS_CRASH"
	ErrorUserStopped           ErrorKind = "USER_STOPPED"
	ErrorCapabilityUnsupported ErrorKind = "CAPABILITY_UNSUPPORTED"
	ErrorSessionGone           ErrorKind = "SESSION_GONE"
)

// AgentError is a typed domain error carrying a normalized ErrorKind.
type AgentError struct {
	Kind    ErrorKind
	Message string
	Err     error
}

func (e *AgentError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" && e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Kind, e.Message, e.Err)
	}
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Kind, e.Err)
	}
	return string(e.Kind)
}

func (e *AgentError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// EventType identifies the normalized payload carried by an AgentEvent.
type EventType string

const (
	EventChunk      EventType = "event.chunk"
	EventBlock      EventType = "event.block"
	EventPermission EventType = "event.permission"
	EventStatus     EventType = "event.status"
	EventError      EventType = "event.error"
)

// SessionState represents the lifecycle state of an agent session.
type SessionState string

const (
	StateRunning           SessionState = "running"
	StateWaitingPermission SessionState = "waiting_permission"
	StatePausedResumable   SessionState = "paused_resumable"
	StateCompleted         SessionState = "completed"
	StateFailed            SessionState = "failed"
)

// PermissionDecision is the user's allow/deny decision for a permission prompt.
type PermissionDecision string

const (
	PermissionAllow PermissionDecision = "allow"
	PermissionDeny  PermissionDecision = "deny"
)

// MCPServerConfig describes a local or remote MCP server injected into an agent session.
type MCPServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
}

// StartRequest configures a new agent session.
type StartRequest struct {
	SessionID     string
	WorkDir       string
	ModelID       string
	InitialPrompt string
	MCPServers    []MCPServerConfig
}

// ResumeRequest resumes a previously captured native agent session.
type ResumeRequest struct {
	SessionID       string
	NativeSessionID string
	WorkDir         string
	ModelID         string
	OverridePrompt  string
	MCPServers      []MCPServerConfig
}

// Input carries a user turn submitted to an active session.
// Raw writes Text unchanged; otherwise the PTY submits Text with CR.
type Input struct {
	Text  string
	Raw   bool
	Audio *AudioInput
}

func textlessAudioUnsupported(input Input) error {
	if input.Audio != nil && input.Text == "" {
		return &AgentError{Kind: ErrorProtocol, Message: "selected model does not support audio input"}
	}
	return nil
}

// PTYResizer updates the live terminal size of a running session.
type PTYResizer interface {
	Resize(ctx context.Context, sessionID string, rows, cols uint16) error
}

// Chunk is a streamed text fragment from the agent or terminal.
type Chunk struct {
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

// Block is a structured rich output block (markdown, code_blob, diff_hunk, terminal).
type Block struct {
	Kind     string `json:"kind"`
	Title    string `json:"title,omitempty"`
	Language string `json:"language,omitempty"`
	Content  string `json:"content"`
}

// PermissionOption describes a selectable option on a native permission prompt.
type PermissionOption struct {
	OptionID string `json:"option_id"`
	Name     string `json:"name"`
	Kind     string `json:"kind,omitempty"`
}

// PermissionRequest is emitted when an agent requires user approval before acting.
type PermissionRequest struct {
	ID         string             `json:"id"`
	ToolCallID string             `json:"tool_call_id,omitempty"`
	Title      string             `json:"title,omitempty"`
	Kind       string             `json:"kind,omitempty"`
	Prompt     string             `json:"prompt,omitempty"`
	Options    []PermissionOption `json:"options,omitempty"`
}

// PermissionReply carries the user's response back to a pending PermissionRequest.
type PermissionReply struct {
	PermissionID string
	Decision     PermissionDecision
	OptionID     string
	Text         string
}

// Status reports a session lifecycle transition.
type Status struct {
	State     SessionState `json:"state"`
	Message   string       `json:"message,omitempty"`
	ErrorKind ErrorKind    `json:"error_kind,omitempty"`
}

// AgentEvent is the normalized event envelope emitted by all AgentProvider adapters.
type AgentEvent struct {
	Type            EventType          `json:"type"`
	SessionID       string             `json:"session_id"`
	NativeSessionID string             `json:"native_session_id,omitempty"`
	Chunk           *Chunk             `json:"chunk,omitempty"`
	Block           *Block             `json:"block,omitempty"`
	Permission      *PermissionRequest `json:"permission,omitempty"`
	Status          *Status            `json:"status,omitempty"`
	Error           *AgentError        `json:"error,omitempty"`
}

// SessionHandle represents a running adapter session and its normalized event stream.
type SessionHandle struct {
	SessionID       string
	NativeSessionID string
	Events          <-chan AgentEvent
}

// AgentProvider is the unified contract implemented by ACP, PTY, and OpenAI-compatible adapters.
type AgentProvider interface {
	StartSession(ctx context.Context, req StartRequest) (*SessionHandle, error)
	SendInput(ctx context.Context, sessionID string, input Input) error
	Resume(ctx context.Context, req ResumeRequest) (*SessionHandle, error)
	RespondPermission(ctx context.Context, sessionID string, reply PermissionReply) error
	Stop(ctx context.Context, sessionID string) error
}
