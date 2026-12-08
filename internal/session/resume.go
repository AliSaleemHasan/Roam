package session

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

// Resume continues sessionID in its existing worktree.
// overridePrompt is forwarded to the same agent when non-empty.
// native_session_id is restored when the session already has one.
func (e *SessionEngine) Resume(ctx context.Context, sessionID, overridePrompt string) (store.Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.cfg.Store == nil {
		return store.Session{}, errors.New("session: store is required")
	}
	ctx, release, err := e.beginSessionOp(ctx, sessionID)
	if err != nil {
		return store.Session{}, err
	}
	defer release()

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return store.Session{}, errEngineClosed
	}
	ms, live := e.sessions[sessionID]
	e.mu.Unlock()

	sess, err := e.Get(ctx, sessionID)
	if err != nil {
		return store.Session{}, err
	}
	if !live {
		ms, err = e.attachStoredSession(ctx, sess)
		if err != nil {
			return store.Session{}, err
		}
	}

	ms.mu.Lock()
	provider := ms.provider
	handleNative := ""
	if ms.handle != nil {
		handleNative = ms.handle.NativeSessionID
	}
	state := ms.state
	ms.mu.Unlock()
	if provider == nil || state != agent.StatePausedResumable {
		return store.Session{}, ErrInvalidTransition
	}

	if err := e.finishLiveRun(ctx, ms); err != nil {
		return store.Session{}, err
	}
	if ms.getState() != agent.StatePausedResumable {
		return store.Session{}, ErrInvalidTransition
	}

	workDir := sess.WorktreePath
	if workDir == "" {
		workDir = ms.workDir
	}
	if workDir == "" {
		workDir = ms.projectPath
	}

	nativeID := strings.TrimSpace(sess.NativeSessionID)
	if nativeID == "" {
		nativeID = strings.TrimSpace(handleNative)
	}
	seedPrompt := ""
	if nativeID == "" {
		cp, cpErr := e.cfg.Store.LatestCheckpoint(ctx, sessionID)
		if cpErr != nil && !errors.Is(cpErr, store.ErrNotFound) {
			return store.Session{}, cpErr
		}
		if cpErr == nil {
			nativeID = strings.TrimSpace(cp.NativeSessionID)
			seedPrompt = cp.SummaryBrief
		}
	}

	freshLease, err := e.holdWriterLease(ms)
	if err != nil {
		return store.Session{}, err
	}
	dropFreshLease := func() {
		if freshLease {
			e.dropWriterLease(ms)
		}
	}

	var handle *agent.SessionHandle
	if nativeID != "" {
		handle, err = provider.Resume(ctx, agent.ResumeRequest{
			SessionID:       sessionID,
			NativeSessionID: nativeID,
			WorkDir:         workDir,
			ModelID:         sess.ModelID,
			OverridePrompt:  overridePrompt,
		})
	} else {
		prompt := overridePrompt
		if prompt == "" {
			prompt = seedPrompt
		}
		handle, err = provider.StartSession(ctx, agent.StartRequest{
			SessionID:     sessionID,
			WorkDir:       workDir,
			ModelID:       sess.ModelID,
			InitialPrompt: prompt,
		})
	}
	if err != nil {
		dropFreshLease()
		return store.Session{}, err
	}

	if err := e.transitionState(ctx, ms, agent.StateRunning); err != nil {
		dropFreshLease()
		stopErr := provider.Stop(context.Background(), sessionID)
		if stopErr != nil {
			return store.Session{}, errors.Join(err, stopErr)
		}
		return store.Session{}, err
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		dropFreshLease()
		return e.abortResume(ms, sessionID)
	}
	e.sessions[sessionID] = ms
	e.wg.Add(1)
	e.mu.Unlock()

	ms.mu.Lock()
	ms.handle = handle
	ms.done = make(chan struct{})
	ms.subsClosed = false
	ms.stopRequested = false
	ms.stopCheckpointErr = nil
	ms.releaseLeaseOnExit = false
	ms.providerStop = make(chan error, 1)
	ms.mu.Unlock()

	go e.runSession(ms)
	return e.Get(ctx, sessionID)
}

func (e *SessionEngine) attachStoredSession(ctx context.Context, sess store.Session) (*managedSession, error) {
	proj, err := e.cfg.Store.GetProject(ctx, sess.ProjectID)
	if err != nil {
		return nil, err
	}
	provider, ok := e.providerFor(sess.AgentID)
	if !ok || provider == nil {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, sess.AgentID)
	}
	workDir := strings.TrimSpace(sess.WorktreePath)
	if workDir == "" {
		workDir = proj.Path
	}
	return &managedSession{
		id:           sess.ID,
		projectPath:  proj.Path,
		workDir:      workDir,
		useWorktree:  strings.TrimSpace(sess.WorktreePath) != "",
		provider:     provider,
		state:        agent.StatePausedResumable,
		subs:         make(map[uint64]chan LiveEvent),
		providerStop: make(chan error, 1),
	}, nil
}

func (e *SessionEngine) abortResume(ms *managedSession, sessionID string) (store.Session, error) {
	rbErr := e.transitionState(context.Background(), ms, agent.StatePausedResumable)
	if errors.Is(rbErr, ErrInvalidTransition) {
		rbErr = nil
	}
	stopErr := ms.getProvider().Stop(context.Background(), sessionID)
	return store.Session{}, errors.Join(errEngineClosed, rbErr, stopErr)
}

func (e *SessionEngine) finishLiveRun(ctx context.Context, ms *managedSession) error {
	ms.mu.Lock()
	done := ms.done
	exited := ms.subsClosed
	provider := ms.provider
	ms.mu.Unlock()
	if done == nil {
		return nil
	}
	if !exited {
		if err := provider.Stop(ctx, ms.id); err != nil {
			return err
		}
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type sessionOpKey struct{}

func (e *SessionEngine) beginSessionOp(ctx context.Context, sessionID string) (context.Context, func(), error) {
	if ctx != nil {
		if id, ok := ctx.Value(sessionOpKey{}).(string); ok && id == sessionID {
			return ctx, func() {}, nil
		}
	}
	e.mu.Lock()
	if e.opBusy == nil {
		e.opBusy = make(map[string]struct{})
	}
	if _, busy := e.opBusy[sessionID]; busy {
		e.mu.Unlock()
		return nil, nil, ErrInvalidTransition
	}
	e.opBusy[sessionID] = struct{}{}
	e.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	release := func() {
		e.mu.Lock()
		delete(e.opBusy, sessionID)
		e.mu.Unlock()
	}
	return context.WithValue(ctx, sessionOpKey{}, sessionID), release, nil
}
