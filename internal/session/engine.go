package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	ErrWorkingTreeBusy      = vcs.ErrWorkingTreeBusy
	ErrInvalidTransition    = errors.New("session: invalid state transition")
	ErrSessionNotFound      = errors.New("session: not found")
	ErrProviderNotFound     = errors.New("session: provider not found")
	ErrSessionFolderMissing = errors.New("The session folder is missing. Start a new session.")
	ErrCouldNotStop         = errors.New("session: could not stop")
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
	Store              store.Store
	Worktrees          *vcs.WorktreeManager
	Leases             *vcs.WriterLease
	Providers          map[string]agent.AgentProvider
	FlushInterval      time.Duration
	DefaultUseWorktree *bool
	OnEventsPersisted  func([]store.Event)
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
	id             string
	projectPath    string
	workDir        string
	initialPrompt  string
	useWorktree    bool
	provider       agent.AgentProvider
	handle         *agent.SessionHandle
	checkpointStep int

	mu                sync.Mutex
	state             agent.SessionState
	seq               int64
	subs              map[uint64]chan LiveEvent
	nextSubID         uint64
	subsClosed        bool
	released          bool
	leaseHeld         bool
	stopRequested     bool
	stopCheckpointErr error
	// releaseLeaseOnExit is set when Stop leaves an already paused session
	// whose run has not exited. That run still owns the in-place tree until
	// it leaves; it then drops the writer lease. Stop does not call the provider.
	releaseLeaseOnExit bool
	// providerStop carries the result of AgentProvider.Stop to runSession.
	// A non-nil error means the process did not pause.
	providerStop chan error

	done chan struct{}
}

func (ms *managedSession) getState() agent.SessionState {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.state
}

func (ms *managedSession) getProvider() agent.AgentProvider {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.provider
}

type SessionEngine struct {
	cfg     EngineConfig
	batcher *EventBatcher

	persistMu   sync.RWMutex
	onPersisted func([]store.Event)

	providersMu sync.RWMutex
	providers   map[string]agent.AgentProvider

	mu       sync.Mutex
	closed   bool
	sessions map[string]*managedSession
	starting map[string]struct{}
	opBusy   map[string]struct{}

	permMu       sync.Mutex
	permInflight map[string]*permResolve
	permSent     map[string]agent.PermissionDecision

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
	providers := cloneProviders(cfg.Providers)
	cfg.Providers = nil

	e := &SessionEngine{
		cfg:          cfg,
		batcher:      NewEventBatcher(cfg.Store, cfg.FlushInterval),
		onPersisted:  cfg.OnEventsPersisted,
		providers:    providers,
		sessions:     make(map[string]*managedSession),
		starting:     make(map[string]struct{}),
		opBusy:       make(map[string]struct{}),
		permInflight: make(map[string]*permResolve),
		permSent:     make(map[string]agent.PermissionDecision),
		repoLock:     make(map[string]*sync.Mutex),
	}
	e.batcher.SetOnPersisted(e.dispatchPersisted)
	return e
}

func (e *SessionEngine) SetOnEventsPersisted(fn func([]store.Event)) {
	e.persistMu.Lock()
	e.onPersisted = fn
	e.persistMu.Unlock()
}

func (e *SessionEngine) PublishPersisted(ev store.Event) {
	e.dispatchPersisted([]store.Event{ev})
}

// WithFlushLock commits events already buffered, then runs fn before a later
// flush can commit. fn must not enqueue, flush, close the batcher, or call WithFlushLock.
func (e *SessionEngine) WithFlushLock(fn func() error) error {
	return e.batcher.withFlushLock(fn)
}

func (e *SessionEngine) dispatchPersisted(events []store.Event) {
	if len(events) == 0 {
		return
	}
	e.persistMu.RLock()
	fn := e.onPersisted
	e.persistMu.RUnlock()
	if fn != nil {
		fn(events)
	}
}

func (e *SessionEngine) SetProviders(providers map[string]agent.AgentProvider) {
	cloned := cloneProviders(providers)
	e.providersMu.Lock()
	e.providers = cloned
	e.providersMu.Unlock()
}

func (e *SessionEngine) providerFor(agentID string) (agent.AgentProvider, bool) {
	e.providersMu.RLock()
	provider, ok := e.providers[agentID]
	e.providersMu.RUnlock()
	return provider, ok
}

func cloneProviders(in map[string]agent.AgentProvider) map[string]agent.AgentProvider {
	out := make(map[string]agent.AgentProvider, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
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

	provider, ok := e.providerFor(req.AgentID)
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

	if err := e.reserveSessionID(sessionID); err != nil {
		return store.Session{}, err
	}

	committed := false
	defer func() {
		if !committed {
			e.mu.Lock()
			delete(e.starting, sessionID)
			e.mu.Unlock()
		}
	}()

	useWorktree := true
	if e.cfg.DefaultUseWorktree != nil {
		useWorktree = *e.cfg.DefaultUseWorktree
	}
	if req.UseWorktree != nil {
		useWorktree = *req.UseWorktree
	}

	workDir, worktreePath, baseRef, effectiveUseWorktree, cleanupWorkspace, err := e.acquireWorkspace(ctx, proj.Path, sessionID, req.BaseRef, useWorktree)
	if err != nil {
		return store.Session{}, err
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
		id:            sessionID,
		projectPath:   proj.Path,
		workDir:       workDir,
		initialPrompt: req.InitialPrompt,
		useWorktree:   effectiveUseWorktree,
		leaseHeld:     !effectiveUseWorktree,
		provider:      provider,
		handle:        handle,
		state:         agent.StateRunning,
		subs:          make(map[uint64]chan LiveEvent),
		providerStop:  make(chan error, 1),
		done:          make(chan struct{}),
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

func (e *SessionEngine) ReadyForInput(ctx context.Context, sessionID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	e.mu.Lock()
	ms, live := e.sessions[sessionID]
	closed := e.closed
	_, busy := e.opBusy[sessionID]
	e.mu.Unlock()
	if live {
		return requireLiveInput(ms)
	}
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}
	if busy {
		return ErrInvalidTransition
	}
	if closed {
		return errEngineClosed
	}
	sess, err := e.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	attached, err := e.attachStoredSession(ctx, sess)
	if err != nil {
		return err
	}
	if attached.useWorktree || e.cfg.Leases == nil {
		return nil
	}
	return e.cfg.Leases.Conflicts(attached.projectPath, attached.id)
}

func requireLiveInput(ms *managedSession) error {
	state := ms.getState()
	if state != agent.StateRunning && state != agent.StateWaitingPermission {
		return ErrInvalidTransition
	}
	return nil
}

func (e *SessionEngine) SendInput(ctx context.Context, sessionID string, input agent.Input) error {
	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return e.sendStoredInput(ctx, sessionID, input)
	}
	return e.sendLiveInput(ctx, ms, sessionID, input)
}

func (e *SessionEngine) sendLiveInput(ctx context.Context, ms *managedSession, sessionID string, input agent.Input) error {
	if err := requireLiveInput(ms); err != nil {
		return err
	}
	return ms.getProvider().SendInput(ctx, sessionID, input)
}

func (e *SessionEngine) sendStoredInput(ctx context.Context, sessionID string, input agent.Input) error {
	if input.Audio != nil {
		if _, err := e.Resume(ctx, sessionID, ""); err != nil {
			return err
		}
		return e.SendInput(ctx, sessionID, input)
	}
	_, err := e.Resume(ctx, sessionID, input.Text)
	return err
}

func (e *SessionEngine) Resize(ctx context.Context, sessionID string, rows, cols uint16) error {
	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return ErrSessionNotFound
	}
	resizer, ok := ms.getProvider().(agent.PTYResizer)
	if !ok || resizer == nil {
		return fmt.Errorf("%w: resize", ErrProviderNotFound)
	}
	return resizer.Resize(ctx, sessionID, rows, cols)
}

func (e *SessionEngine) Stop(ctx context.Context, sessionID string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	e.mu.Lock()
	ms, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return e.stopStoredSession(ctx, sessionID)
	}

	if state := ms.getState(); isTerminal(state) || state == agent.StatePausedResumable {
		if state == agent.StatePausedResumable {
			e.releasePausedLease(ms)
		}
		return nil
	}

	ms.mu.Lock()
	ms.stopRequested = true
	done := ms.done
	provider := ms.provider
	ms.mu.Unlock()

	stopErr := provider.Stop(ctx, sessionID)
	ms.publishProviderStop(stopErr)

	select {
	case <-done:
	case <-ctx.Done():
		e.releasePausedLease(ms)
		return ctx.Err()
	}

	ms.mu.Lock()
	cpErr := ms.stopCheckpointErr
	ms.mu.Unlock()
	if cpErr != nil && stopErr == nil {
		stopErr = cpErr
	}

	if err := e.batcher.Flush(ctx); err != nil && stopErr == nil {
		stopErr = err
	}

	if stopErr == nil {
		if err := e.transitionState(ctx, ms, agent.StatePausedResumable); err != nil && !errors.Is(err, ErrInvalidTransition) {
			stopErr = err
		}
	}

	if stopErr != nil && ms.getState() != agent.StatePausedResumable {
		return stopErr
	}

	if ms.getState() == agent.StatePausedResumable {
		e.dropWriterLease(ms)
		return stopErr
	}

	e.releaseSessionResources(ctx, ms)

	e.mu.Lock()
	delete(e.sessions, sessionID)
	e.mu.Unlock()

	return stopErr
}

// Delete removes one session row. A running or waiting_permission session is
// stopped first; if that stop does not pause it, the row stays.
// removeWorktree runs only when this session used a roam worktree.
// The project row and its directory are not changed.
func (e *SessionEngine) Delete(ctx context.Context, sessionID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}

	sess, err := e.cfg.Store.GetSession(ctx, sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if sessionNeedsStop(sess.Status) {
		stopErr := e.Stop(ctx, sessionID)
		if errors.Is(stopErr, ErrSessionNotFound) {
			return nil
		}
		after, getErr := e.cfg.Store.GetSession(ctx, sessionID)
		if errors.Is(getErr, store.ErrNotFound) {
			return nil
		}
		if getErr != nil {
			return getErr
		}
		if !sessionStopSettled(after.Status) {
			return ErrCouldNotStop
		}
		sess = after
	}

	if err := e.removeUsedWorktree(ctx, sess); err != nil {
		return err
	}
	if err := e.cfg.Store.DeleteSession(ctx, sessionID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}

	e.mu.Lock()
	delete(e.sessions, sessionID)
	e.mu.Unlock()
	return nil
}

func sessionNeedsStop(status string) bool {
	switch agent.SessionState(status) {
	case agent.StateRunning, agent.StateWaitingPermission:
		return true
	default:
		return false
	}
}

func sessionStopSettled(status string) bool {
	switch agent.SessionState(status) {
	case agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
		return true
	default:
		return false
	}
}

// removeUsedWorktree calls removeWorktree only when the session used one.
// An in-place session releases its writer lease and leaves the project directory.
func (e *SessionEngine) removeUsedWorktree(ctx context.Context, sess store.Session) error {
	e.mu.Lock()
	ms, live := e.sessions[sess.ID]
	e.mu.Unlock()

	if live && !ms.useWorktree {
		e.dropWriterLease(ms)
		return nil
	}
	if !live && strings.TrimSpace(sess.WorktreePath) == "" {
		return nil
	}

	sessionID := sess.ID
	var repoPath string
	if live {
		repoPath = ms.projectPath
		sessionID = ms.id
	} else {
		proj, err := e.cfg.Store.GetProject(ctx, sess.ProjectID)
		if err != nil {
			return err
		}
		repoPath = proj.Path
	}
	if e.cfg.Worktrees == nil {
		return errors.New("session: worktree manager is required")
	}
	if err := e.removeWorktree(ctx, repoPath, sessionID); err != nil {
		return err
	}
	if live {
		ms.mu.Lock()
		ms.released = true
		ms.mu.Unlock()
	}
	return nil
}

// stopStoredSession pauses a row whose process is already gone.
// Terminal and already paused rows are left as they are.
func (e *SessionEngine) stopStoredSession(ctx context.Context, sessionID string) error {
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}
	sess, err := e.cfg.Store.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrSessionNotFound
		}
		return err
	}
	switch agent.SessionState(sess.Status) {
	case agent.StateRunning, agent.StateWaitingPermission:
		return e.cfg.Store.UpdateSessionStatus(ctx, sessionID, string(agent.StatePausedResumable))
	default:
		return nil
	}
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
		if err := ms.getProvider().Stop(ctx, ms.id); err != nil && firstErr == nil {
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
	ms.mu.Lock()
	done := ms.done
	ms.mu.Unlock()
	defer close(done)
	defer func() {
		ms.mu.Lock()
		ms.subsClosed = true
		for id, ch := range ms.subs {
			close(ch)
			delete(ms.subs, id)
		}
		releaseLease := ms.releaseLeaseOnExit
		ms.releaseLeaseOnExit = false
		state := ms.state
		ms.mu.Unlock()
		if releaseLease && state == agent.StatePausedResumable {
			e.dropWriterLease(ms)
		}
	}()

	if ms.handle != nil && ms.handle.Events != nil {
		for ev := range ms.handle.Events {
			e.handleAgentEvent(ms, ev)
		}
	}

	// A refused provider stop must not checkpoint or persist paused_resumable.
	if e.shouldCheckpointStop(ms) && ms.providerStopResult() == nil {
		if err := e.saveFailureCheckpoint(context.Background(), ms, agent.ErrorUserStopped, ""); err != nil {
			ms.noteStopCheckpointErr(err)
		}
		if err := e.transitionState(context.Background(), ms, agent.StatePausedResumable); err != nil && !errors.Is(err, ErrInvalidTransition) {
			ms.noteStopCheckpointErr(err)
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

	if ev.Type == agent.EventPermission {
		if ev.Permission == nil || strings.TrimSpace(ev.Permission.ID) == "" {
			e.failUnstoredPermission(ctx, ms, errors.New("session: permission id is required"))
			return
		}
		if err := e.persistPermissionPrompt(ctx, ms.id, *ev.Permission); err != nil {
			if !e.permissionRowExists(ctx, ms.id, ev.Permission.ID) {
				e.failUnstoredPermission(ctx, ms, err)
				return
			}
		}
	}

	e.publishLive(ctx, ms, string(ev.Type), encodeEventPayload(ev), ev)

	if ev.Type == agent.EventError && ev.Error != nil && isRecoverableFailure(ev.Error.Kind) {
		if err := e.saveFailureCheckpoint(ctx, ms, ev.Error.Kind, ev.Error.Message); err != nil {
			e.failRecoverableCheckpoint(ctx, ms, ev, err)
			return
		}
	}

	if !hasTransition {
		return
	}
	err := e.transitionState(ctx, ms, targetState)
	if err != nil && !errors.Is(err, ErrInvalidTransition) && ev.Type == agent.EventError && ev.Error != nil && isRecoverableFailure(ev.Error.Kind) {
		ms.noteStopCheckpointErr(err)
	}
}

func (e *SessionEngine) failUnstoredPermission(ctx context.Context, ms *managedSession, cause error) {
	if cause == nil {
		cause = errors.New("session: permission was not stored")
	}
	ev := agent.AgentEvent{
		Type:      agent.EventError,
		SessionID: ms.id,
		Error: &agent.AgentError{
			Kind:    agent.ErrorProtocol,
			Message: cause.Error(),
		},
	}
	e.publishLive(ctx, ms, string(agent.EventError), encodeEventPayload(ev), ev)
	if err := e.transitionState(ctx, ms, agent.StateFailed); err != nil && !errors.Is(err, ErrInvalidTransition) {
		ms.noteStopCheckpointErr(err)
	}
}

func (e *SessionEngine) failRecoverableCheckpoint(ctx context.Context, ms *managedSession, ev agent.AgentEvent, cause error) {
	ms.noteStopCheckpointErr(cause)
	statusEv := agent.AgentEvent{
		Type:            agent.EventStatus,
		SessionID:       ms.id,
		NativeSessionID: ev.NativeSessionID,
		Status: &agent.Status{
			State:     agent.StateFailed,
			Message:   cause.Error(),
			ErrorKind: ev.Error.Kind,
		},
	}
	e.publishLive(ctx, ms, string(agent.EventStatus), encodeEventPayload(statusEv), statusEv)
	if err := e.transitionState(ctx, ms, agent.StateFailed); err != nil && !errors.Is(err, ErrInvalidTransition) {
		ms.noteStopCheckpointErr(err)
	}
}

func (e *SessionEngine) publishLive(ctx context.Context, ms *managedSession, kind, payload string, ev agent.AgentEvent) {
	now := time.Now().Unix()
	ms.mu.Lock()
	ms.seq++
	seq := ms.seq
	liveEv := LiveEvent{
		SessionID:   ms.id,
		Seq:         seq,
		Kind:        kind,
		PayloadJSON: payload,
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
		Kind:        kind,
		PayloadJSON: payload,
		CreatedAt:   now,
	})
}

func (e *SessionEngine) shouldCheckpointStop(ms *managedSession) bool {
	if !ms.stopWasRequested() || isTerminal(ms.getState()) {
		return false
	}
	return true
}

func (ms *managedSession) stopWasRequested() bool {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.stopRequested
}

func (ms *managedSession) publishProviderStop(err error) {
	ms.mu.Lock()
	ch := ms.providerStop
	ms.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- err:
	default:
	}
}

func (ms *managedSession) providerStopResult() error {
	ms.mu.Lock()
	ch := ms.providerStop
	ms.mu.Unlock()
	if ch == nil {
		return nil
	}
	return <-ch
}

func (ms *managedSession) noteStopCheckpointErr(err error) {
	if err == nil {
		return
	}
	ms.mu.Lock()
	if ms.stopCheckpointErr == nil {
		ms.stopCheckpointErr = err
	}
	ms.mu.Unlock()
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

func (e *SessionEngine) holdWriterLease(ms *managedSession) (bool, error) {
	if ms.useWorktree || e.cfg.Leases == nil {
		return false, nil
	}
	ms.mu.Lock()
	held := ms.leaseHeld
	ms.mu.Unlock()
	if held {
		return false, nil
	}
	if err := e.cfg.Leases.Acquire(ms.projectPath, ms.id); err != nil {
		return false, err
	}
	ms.mu.Lock()
	already := ms.leaseHeld
	ms.leaseHeld = true
	ms.mu.Unlock()
	if already {
		return false, nil
	}
	return true, nil
}

// releasePausedLease frees the in-place writer lease after a stop that must
// not call the provider. A run that is still reading events keeps the lease
// until it exits, so a new session cannot write the same tree underneath it.
func (e *SessionEngine) releasePausedLease(ms *managedSession) {
	ms.mu.Lock()
	exited := ms.subsClosed
	paused := ms.state == agent.StatePausedResumable
	if !exited {
		ms.releaseLeaseOnExit = true
	}
	ms.mu.Unlock()
	if exited && paused {
		e.dropWriterLease(ms)
	}
}

func (e *SessionEngine) dropWriterLease(ms *managedSession) {
	if ms.useWorktree || e.cfg.Leases == nil {
		return
	}
	e.cfg.Leases.Release(ms.projectPath, ms.id)
	ms.mu.Lock()
	ms.leaseHeld = false
	ms.mu.Unlock()
}

func (e *SessionEngine) releaseSessionResources(ctx context.Context, ms *managedSession) {
	ms.mu.Lock()
	if ms.released {
		ms.mu.Unlock()
		return
	}
	ms.released = true
	ms.leaseHeld = false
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

func (e *SessionEngine) reserveSessionID(sessionID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.closed {
		return errEngineClosed
	}
	if _, exists := e.sessions[sessionID]; exists {
		return fmt.Errorf("%w: %s", errSessionAlreadyExists, sessionID)
	}
	if _, pending := e.starting[sessionID]; pending {
		return fmt.Errorf("%w: %s", errSessionAlreadyExists, sessionID)
	}
	e.starting[sessionID] = struct{}{}
	return nil
}

func (e *SessionEngine) acquireWorkspace(
	ctx context.Context,
	projectPath, sessionID, rawBaseRef string,
	useWorktree bool,
) (workDir, worktreePath, baseRef string, effectiveUseWorktree bool, cleanup func(), err error) {
	workDir = projectPath
	baseRef = strings.TrimSpace(rawBaseRef)
	effectiveUseWorktree = useWorktree && hasGitHead(ctx, projectPath)

	if effectiveUseWorktree {
		if e.cfg.Worktrees == nil {
			return "", "", "", false, nil, errors.New("session: worktree manager is required")
		}
		if baseRef == "" {
			baseRef = "HEAD"
		}
		wtPath, wtErr := e.createWorktree(ctx, projectPath, sessionID, baseRef)
		if wtErr != nil {
			return "", "", "", false, nil, wtErr
		}
		workDir = wtPath
		worktreePath = wtPath
	} else if leaseErr := e.cfg.Leases.Acquire(projectPath, sessionID); leaseErr != nil {
		return "", "", "", false, nil, leaseErr
	}

	cleanup = func() {
		if effectiveUseWorktree {
			_ = e.removeWorktree(context.Background(), projectPath, sessionID)
		} else {
			e.cfg.Leases.Release(projectPath, sessionID)
		}
	}
	return workDir, worktreePath, baseRef, effectiveUseWorktree, cleanup, nil
}

func hasGitHead(ctx context.Context, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd.Run() == nil
}

func generateSessionID() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("session: generate id: %w", err)
	}
	return "sess-" + hex.EncodeToString(buf[:]), nil
}
