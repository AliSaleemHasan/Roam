package session

import (
	"context"
	"errors"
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
	if !live || ms.provider == nil || ms.getState() != agent.StatePausedResumable {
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
	if nativeID == "" && ms.handle != nil {
		nativeID = strings.TrimSpace(ms.handle.NativeSessionID)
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

	var handle *agent.SessionHandle
	if nativeID != "" {
		handle, err = ms.provider.Resume(ctx, agent.ResumeRequest{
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
		handle, err = ms.provider.StartSession(ctx, agent.StartRequest{
			SessionID:     sessionID,
			WorkDir:       workDir,
			ModelID:       sess.ModelID,
			InitialPrompt: prompt,
		})
	}
	if err != nil {
		return store.Session{}, err
	}

	if err := e.transitionState(ctx, ms, agent.StateRunning); err != nil {
		stopErr := ms.provider.Stop(context.Background(), sessionID)
		if stopErr != nil {
			return store.Session{}, errors.Join(err, stopErr)
		}
		return store.Session{}, err
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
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
	ms.mu.Unlock()

	go e.runSession(ms)
	return e.Get(ctx, sessionID)
}

func (e *SessionEngine) abortResume(ms *managedSession, sessionID string) (store.Session, error) {
	rbErr := e.transitionState(context.Background(), ms, agent.StatePausedResumable)
	if errors.Is(rbErr, ErrInvalidTransition) {
		rbErr = nil
	}
	stopErr := ms.provider.Stop(context.Background(), sessionID)
	return store.Session{}, errors.Join(errEngineClosed, rbErr, stopErr)
}

func (e *SessionEngine) finishLiveRun(ctx context.Context, ms *managedSession) error {
	ms.mu.Lock()
	done := ms.done
	exited := ms.subsClosed
	ms.mu.Unlock()
	if done == nil {
		return nil
	}
	if !exited {
		if err := ms.provider.Stop(ctx, ms.id); err != nil {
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
