package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	DefaultFlushInterval = 50 * time.Millisecond
	EventKindCheckpoint  = "event.checkpoint"

	subscriberBufferSize = 256
)

var (
	ErrWorkingTreeBusy   = vcs.ErrWorkingTreeBusy
	ErrInvalidTransition = errors.New("session: invalid state transition")
	ErrSessionNotFound   = errors.New("session: not found")
	ErrProviderNotFound     = errors.New("session: provider not found")
	errEngineClosed         = errors.New("session: engine closed")
	errSessionAlreadyExists = errors.New("session: already exists")
)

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

type EngineConfig struct {
	Store         store.Store
	Worktrees     *vcs.WorktreeManager
	Leases        *vcs.WriterLease
	Providers     map[string]agent.AgentProvider
	FlushInterval time.Duration
}

type LiveEvent struct {
	SessionID   string
	Seq         int64
	Kind        string
	PayloadJSON string
	Event       agent.AgentEvent
	CreatedAt   int64
}

type managedSession struct {
	id          string
	projectPath string
	useWorktree bool
	provider    agent.AgentProvider
	handle      *agent.SessionHandle

	mu         sync.Mutex
	state      agent.SessionState
	seq        int64
	subs       map[uint64]chan LiveEvent
	nextSubID  uint64
	subsClosed bool
	released   bool

	done chan struct{}
}

func (ms *managedSession) getState() agent.SessionState {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.state
}

type SessionEngine struct {
	cfg     EngineConfig
	batcher *EventBatcher

	mu       sync.Mutex
	closed   bool
	sessions map[string]*managedSession
	starting map[string]struct{}

	repoMu   sync.Mutex
	repoLock map[string]*sync.Mutex

	wg sync.WaitGroup
}

func NewSessionEngine(cfg EngineConfig) *SessionEngine {
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = DefaultFlushInterval
	}
	if cfg.Leases == nil {
		cfg.Leases = vcs.NewWriterLease()
	}
	providers := make(map[string]agent.AgentProvider, len(cfg.Providers))
	for k, v := range cfg.Providers {
		providers[k] = v
	}
	cfg.Providers = providers

	return &SessionEngine{
		cfg:      cfg,
		batcher:  NewEventBatcher(cfg.Store, cfg.FlushInterval),
		sessions: make(map[string]*managedSession),
		starting: make(map[string]struct{}),
		repoLock: make(map[string]*sync.Mutex),
	}
}

func (e *SessionEngine) Create(ctx context.Context, req CreateRequest) (store.Session, error) {
	if e.cfg.Store == nil {
		return store.Session{}, errors.New("session: store is required")
	}

	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return store.Session{}, errEngineClosed
	}

	provider, ok := e.cfg.Providers[req.AgentID]
	if !ok || provider == nil {
		return store.Session{}, fmt.Errorf("%w: %s", ErrProviderNotFound, req.AgentID)
	}

	proj, err := e.cfg.Store.GetProject(ctx, req.ProjectID)
	if err != nil {
		return store.Session{}, err
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		sessionID, err = generateSessionID()
		if err != nil {
			return store.Session{}, err
		}
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return store.Session{}, errEngineClosed
	}
	if _, exists := e.sessions[sessionID]; exists {
		e.mu.Unlock()
		return store.Session{}, fmt.Errorf("%w: %s", errSessionAlreadyExists, sessionID)
	}
	if _, pending := e.starting[sessionID]; pending {
		e.mu.Unlock()
		return store.Session{}, fmt.Errorf("%w: %s", errSessionAlreadyExists, sessionID)
	}
	e.starting[sessionID] = struct{}{}
	e.mu.Unlock()

	committed := false
	defer func() {
		if !committed {
			e.mu.Lock()
			delete(e.starting, sessionID)
			e.mu.Unlock()
		}
	}()

	useWorktree := true
	if req.UseWorktree != nil {
		useWorktree = *req.UseWorktree
	}

	workDir := proj.Path
	worktreePath := ""
	baseRef := strings.TrimSpace(req.BaseRef)
	if useWorktree {
		if e.cfg.Worktrees == nil {
			return store.Session{}, errors.New("session: worktree manager is required")
		}
		if baseRef == "" {
			baseRef = "HEAD"
		}
		wtPath, err := e.createWorktree(ctx, proj.Path, sessionID, baseRef)
		if err != nil {
			return store.Session{}, err
		}
		workDir = wtPath
		worktreePath = wtPath
	} else {
		if err := e.cfg.Leases.Acquire(proj.Path, sessionID); err != nil {
			return store.Session{}, err
		}
	}

	cleanupWorkspace := func() {
		if useWorktree {
			_ = e.removeWorktree(context.Background(), proj.Path, sessionID)
		} else {
			e.cfg.Leases.Release(proj.Path, sessionID)
		}
	}

	handle, err := provider.StartSession(ctx, agent.StartRequest{
		SessionID:     sessionID,
		WorkDir:       workDir,
		ModelID:       req.ModelID,
		InitialPrompt: req.InitialPrompt,
		MCPServers:    req.MCPServers,
	})
	if err != nil {
		cleanupWorkspace()
		return store.Session{}, err
	}

	sess := store.Session{
		ID:              sessionID,
		ProjectID:       req.ProjectID,
		AgentID:         req.AgentID,
		ModelID:         req.ModelID,
		WorktreePath:    worktreePath,
		Branch:          baseRef,
		Status:          string(agent.StateRunning),
		NativeSessionID: handle.NativeSessionID,
		UpdatedAt:       time.Now().Unix(),
	}
	if err := e.cfg.Store.CreateSession(ctx, sess); err != nil {
		_ = provider.Stop(context.Background(), sessionID)
		cleanupWorkspace()
		return store.Session{}, err
	}

	ms := &managedSession{
		id:          sessionID,
		projectPath: proj.Path,
		useWorktree: useWorktree,
		provider:    provider,
		handle:      handle,
		state:       agent.StateRunning,
		subs:        make(map[uint64]chan LiveEvent),
		done:        make(chan struct{}),
	}

	e.mu.Lock()
	delete(e.starting, sessionID)
	if e.closed {
		e.mu.Unlock()
		_ = provider.Stop(context.Background(), sessionID)
		cleanupWorkspace()
		return store.Session{}, errEngineClosed
	}
	e.sessions[sessionID] = ms
	e.wg.Add(1)
	committed = true
	e.mu.Unlock()

	go e.runSession(ms)
	return sess, nil
}

func (e *SessionEngine) SendInput(ctx context.Context, sessionID string, input agent.Input) error {
	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return ErrSessionNotFound
	}

	state := ms.getState()
	if isTerminal(state) || state == agent.StatePausedResumable {
		return ErrInvalidTransition
	}

	return ms.provider.SendInput(ctx, sessionID, input)
}

func (e *SessionEngine) Stop(ctx context.Context, sessionID string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		if _, err := e.cfg.Store.GetSession(ctx, sessionID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return ErrSessionNotFound
			}
			return err
		}
		return nil
	}

	stopErr := ms.provider.Stop(ctx, sessionID)

	select {
	case <-ms.done:
	case <-ctx.Done():
		return ctx.Err()
	}

	if err := e.batcher.Flush(ctx); err != nil && stopErr == nil {
		stopErr = err
	}

	if err := e.transitionState(ctx, ms, agent.StatePausedResumable); err != nil && !errors.Is(err, ErrInvalidTransition) && stopErr == nil {
		stopErr = err
	}

	e.releaseSessionResources(ctx, ms)

	e.mu.Lock()
	delete(e.sessions, sessionID)
	e.mu.Unlock()

	return stopErr
}

func (e *SessionEngine) Get(ctx context.Context, sessionID string) (store.Session, error) {
	if e.cfg.Store == nil {
		return store.Session{}, errors.New("session: store is required")
	}
	sess, err := e.cfg.Store.GetSession(ctx, sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Session{}, ErrSessionNotFound
	}
	return sess, err
}

func (e *SessionEngine) Subscribe(sessionID string) (<-chan LiveEvent, func(), error) {
	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return nil, nil, ErrSessionNotFound
	}

	ch := make(chan LiveEvent, subscriberBufferSize)
	ms.mu.Lock()
	if ms.subsClosed {
		ms.mu.Unlock()
		return nil, nil, ErrSessionNotFound
	}
	subID := ms.nextSubID
	ms.nextSubID++
	ms.subs[subID] = ch
	ms.mu.Unlock()

	unsub := func() {
		ms.mu.Lock()
		delete(ms.subs, subID)
		ms.mu.Unlock()
	}
	return ch, unsub, nil
}

func (e *SessionEngine) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	e.mu.Lock()
	e.closed = true
	active := make([]*managedSession, 0, len(e.sessions))
	for _, ms := range e.sessions {
		active = append(active, ms)
	}
	e.mu.Unlock()

	var firstErr error
	for _, ms := range active {
		if err := ms.provider.Stop(ctx, ms.id); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	e.wg.Wait()

	if err := e.batcher.Close(ctx); err != nil && firstErr == nil {
		firstErr = err
	}

	for _, ms := range active {
		state := ms.getState()
		if !isTerminal(state) && state != agent.StatePausedResumable {
			if err := e.transitionState(ctx, ms, agent.StatePausedResumable); err != nil && !errors.Is(err, ErrInvalidTransition) && firstErr == nil {
				firstErr = err
			}
		}
		e.releaseSessionResources(ctx, ms)
	}

	e.mu.Lock()
	clear(e.sessions)
	e.mu.Unlock()

	return firstErr
}

func (e *SessionEngine) runSession(ms *managedSession) {
	defer e.wg.Done()
	defer close(ms.done)
	defer func() {
		ms.mu.Lock()
		ms.subsClosed = true
		for id, ch := range ms.subs {
			close(ch)
			delete(ms.subs, id)
		}
		ms.mu.Unlock()
	}()

	if ms.handle != nil && ms.handle.Events != nil {
		for ev := range ms.handle.Events {
			e.handleAgentEvent(ms, ev)
		}
	}

	_ = e.batcher.Flush(context.Background())

	if isTerminal(ms.getState()) {
		e.releaseSessionResources(context.Background(), ms)
		e.mu.Lock()
		if e.sessions[ms.id] == ms {
			delete(e.sessions, ms.id)
		}
		e.mu.Unlock()
	}
}

func (e *SessionEngine) handleAgentEvent(ms *managedSession, ev agent.AgentEvent) {
	ctx := context.Background()
	targetState, hasTransition := targetStateForEvent(ev)

	if ev.Type == agent.EventStatus && hasTransition {
		if !canTransition(ms.getState(), targetState) {
			return
		}
	}

	now := time.Now().Unix()
	payloadJSON := encodeEventPayload(ev)

	ms.mu.Lock()
	ms.seq++
	seq := ms.seq
	liveEv := LiveEvent{
		SessionID:   ms.id,
		Seq:         seq,
		Kind:        string(ev.Type),
		PayloadJSON: payloadJSON,
		Event:       ev,
		CreatedAt:   now,
	}
	for _, ch := range ms.subs {
		select {
		case ch <- liveEv:
		default:
		}
	}
	ms.mu.Unlock()

	_ = e.batcher.Enqueue(ctx, store.Event{
		SessionID:   ms.id,
		Seq:         seq,
		Kind:        string(ev.Type),
		PayloadJSON: payloadJSON,
		CreatedAt:   now,
	})

	if hasTransition {
		_ = e.transitionState(ctx, ms, targetState)
	}
}

func (e *SessionEngine) transitionState(ctx context.Context, ms *managedSession, target agent.SessionState) error {
	ms.mu.Lock()
	current := ms.state
	if !canTransition(current, target) {
		ms.mu.Unlock()
		return ErrInvalidTransition
	}
	if current == target {
		ms.mu.Unlock()
		return nil
	}
	ms.state = target
	ms.mu.Unlock()

	if err := e.cfg.Store.UpdateSessionStatus(ctx, ms.id, string(target)); err != nil {
		ms.mu.Lock()
		if ms.state == target {
			ms.state = current
		}
		ms.mu.Unlock()
		return err
	}
	return nil
}

func (e *SessionEngine) releaseSessionResources(ctx context.Context, ms *managedSession) {
	ms.mu.Lock()
	if ms.released {
		ms.mu.Unlock()
		return
	}
	ms.released = true
	ms.mu.Unlock()

	if ms.useWorktree {
		if e.cfg.Worktrees != nil {
			_ = e.removeWorktree(ctx, ms.projectPath, ms.id)
		}
	} else if e.cfg.Leases != nil {
		e.cfg.Leases.Release(ms.projectPath, ms.id)
	}
}

func (e *SessionEngine) lockForRepo(repoPath string) *sync.Mutex {
	e.repoMu.Lock()
	defer e.repoMu.Unlock()
	m, ok := e.repoLock[repoPath]
	if !ok {
		m = &sync.Mutex{}
		e.repoLock[repoPath] = m
	}
	return m
}

func (e *SessionEngine) createWorktree(ctx context.Context, repoPath, sessionID, baseRef string) (string, error) {
	m := e.lockForRepo(repoPath)
	m.Lock()
	defer m.Unlock()
	return e.cfg.Worktrees.Create(ctx, repoPath, sessionID, baseRef)
}

func (e *SessionEngine) removeWorktree(ctx context.Context, repoPath, sessionID string) error {
	m := e.lockForRepo(repoPath)
	m.Lock()
	defer m.Unlock()
	return e.cfg.Worktrees.Remove(ctx, repoPath, sessionID)
}

func targetStateForEvent(ev agent.AgentEvent) (agent.SessionState, bool) {
	switch ev.Type {
	case agent.EventPermission:
		return agent.StateWaitingPermission, true
	case agent.EventError:
		return agent.StateFailed, true
	case agent.EventStatus:
		if ev.Status != nil && ev.Status.State != "" {
			return ev.Status.State, true
		}
	}
	return "", false
}

func canTransition(from, to agent.SessionState) bool {
	if from == to {
		return true
	}
	switch from {
	case agent.StateRunning:
		switch to {
		case agent.StateWaitingPermission, agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
			return true
		}
	case agent.StateWaitingPermission:
		switch to {
		case agent.StateRunning, agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
			return true
		}
	case agent.StatePausedResumable:
		switch to {
		case agent.StateRunning, agent.StateFailed:
			return true
		}
	case agent.StateCompleted, agent.StateFailed:
		return false
	}
	return false
}

func isTerminal(state agent.SessionState) bool {
	return state == agent.StateCompleted || state == agent.StateFailed
}

func encodeEventPayload(ev agent.AgentEvent) string {
	var raw any
	switch ev.Type {
	case agent.EventChunk:
		if ev.Chunk != nil {
			raw = ev.Chunk
		}
	case agent.EventBlock:
		if ev.Block != nil {
			raw = ev.Block
		}
	case agent.EventPermission:
		if ev.Permission != nil {
			raw = ev.Permission
		}
	case agent.EventStatus:
		if ev.Status != nil {
			raw = ev.Status
		}
	case agent.EventError:
		if ev.Error != nil {
			raw = struct {
				Kind    agent.ErrorKind `json:"kind"`
				Message string          `json:"message,omitempty"`
				Error   string          `json:"error,omitempty"`
			}{
				Kind:    ev.Error.Kind,
				Message: ev.Error.Message,
				Error:   ev.Error.Error(),
			}
		}
	default:
		raw = ev
	}
	if raw == nil {
		return "{}"
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func generateSessionID() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("session: generate id: %w", err)
	}
	return "sess-" + hex.EncodeToString(buf[:]), nil
}
