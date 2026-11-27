package session

import (
	"context"
	"errors"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	DefaultFlushInterval = 50 * time.Millisecond
	EventKindCheckpoint  = "event.checkpoint"
)

var (
	ErrWorkingTreeBusy   = vcs.ErrWorkingTreeBusy
	ErrInvalidTransition = errors.New("session: invalid state transition")
	ErrSessionNotFound   = errors.New("session: not found")
	ErrProviderNotFound  = errors.New("session: provider not found")
	errNotImplemented    = errors.New("not implemented")
)

// CreateRequest configures a new managed session.
type CreateRequest struct {
	SessionID     string
	ProjectID     string
	AgentID       string
	ModelID       string
	InitialPrompt string
	BaseRef       string
	UseWorktree   *bool
	MCPServers    []agent.MCPServerConfig
}

// EngineConfig configures a SessionEngine.
type EngineConfig struct {
	Store         store.Store
	Worktrees     *vcs.WorktreeManager
	Leases        *vcs.WriterLease
	Providers     map[string]agent.AgentProvider
	FlushInterval time.Duration
}

// LiveEvent is delivered immediately to live subscribers.
type LiveEvent struct {
	SessionID   string
	Seq         int64
	Kind        string
	PayloadJSON string
	Event       agent.AgentEvent
	CreatedAt   int64
}

// SessionEngine orchestrates concurrent agent sessions across multiple projects.
type SessionEngine struct {
	cfg EngineConfig
}

// NewSessionEngine constructs a SessionEngine.
func NewSessionEngine(cfg EngineConfig) *SessionEngine {
	return &SessionEngine{cfg: cfg}
}

// Create spawns a new isolated session goroutine, binding a git worktree (default) or WriterLease.
func (e *SessionEngine) Create(ctx context.Context, req CreateRequest) (store.Session, error) {
	return store.Session{}, errNotImplemented
}

// SendInput delivers user input to an active session's AgentProvider.
func (e *SessionEngine) SendInput(ctx context.Context, sessionID string, input agent.Input) error {
	return errNotImplemented
}

// Stop stops an active session, transitions it to paused_resumable, flushes pending events, and releases leases.
func (e *SessionEngine) Stop(ctx context.Context, sessionID string) error {
	return errNotImplemented
}

// Get returns the current persisted session record.
func (e *SessionEngine) Get(ctx context.Context, sessionID string) (store.Session, error) {
	return store.Session{}, errNotImplemented
}

// Subscribe attaches a live subscriber channel to a session and returns a channel plus unsubscribe func.
func (e *SessionEngine) Subscribe(sessionID string) (<-chan LiveEvent, func(), error) {
	return nil, nil, errNotImplemented
}

// Close gracefully shuts down all active sessions and flushes pending events.
func (e *SessionEngine) Close(ctx context.Context) error {
	return errNotImplemented
}
