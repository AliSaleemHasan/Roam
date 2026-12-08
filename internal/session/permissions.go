package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	permissionPromptPending = "pending"
	permissionPromptExpired = "expired"
)

var ErrPermissionExpired = errors.New("This permission expired. Send a message to continue.")

// HandlePermissionRequest stores req on permission_prompts and moves the
// session to waiting_permission. ToolName is req.Title, status is pending,
// and PayloadJSON is the JSON permission request.
func (e *SessionEngine) HandlePermissionRequest(ctx context.Context, sessionID string, req agent.PermissionRequest) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errEngineClosed
	}
	ms, live := e.sessions[sessionID]
	e.mu.Unlock()
	if !live {
		return ErrSessionNotFound
	}

	if err := e.persistPermissionPrompt(ctx, sessionID, req); err != nil {
		return err
	}
	return e.transitionState(ctx, ms, agent.StateWaitingPermission)
}

func (e *SessionEngine) persistPermissionPrompt(ctx context.Context, sessionID string, req agent.PermissionRequest) error {
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("session: encode permission request: %w", err)
	}
	return e.cfg.Store.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID:          req.ID,
		SessionID:   sessionID,
		ToolName:    req.Title,
		PayloadJSON: string(payload),
		Status:      permissionPromptPending,
	})
}

func (e *SessionEngine) permissionRowExists(ctx context.Context, sessionID, permID string) bool {
	if e.cfg.Store == nil || strings.TrimSpace(permID) == "" {
		return false
	}
	prompt, err := e.cfg.Store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		return false
	}
	return prompt.SessionID == sessionID
}

// ResolvePermission delivers decision to the waiting agent once.
// A pending prompt whose stored session is not held by this process is marked expired.
// A second call for the same perm_id keeps the first decision and does not reply again.
func (e *SessionEngine) ResolvePermission(ctx context.Context, sessionID, permID string, decision agent.PermissionDecision) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.cfg.Store == nil {
		return errors.New("session: store is required")
	}

	prompt, err := e.cfg.Store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		return err
	}
	if prompt.SessionID != sessionID {
		return fmt.Errorf("session: permission %q is not for session %q", permID, sessionID)
	}
	if prompt.Status != permissionPromptPending {
		return nil
	}
	if decision != agent.PermissionAllow && decision != agent.PermissionDeny {
		return fmt.Errorf("session: unsupported permission decision %q", decision)
	}

	call, leader := e.beginPerm(permID)
	if !leader {
		<-call.done
		e.permMu.Lock()
		err = call.err
		e.permMu.Unlock()
		return err
	}
	defer func() { e.finishPerm(permID, call, err) }()

	prompt, err = e.cfg.Store.GetPermissionPrompt(ctx, permID)
	if err != nil {
		return err
	}
	if prompt.SessionID != sessionID {
		return fmt.Errorf("session: permission %q is not for session %q", permID, sessionID)
	}
	if prompt.Status != permissionPromptPending {
		return nil
	}

	e.mu.Lock()
	closed := e.closed
	ms, live := e.sessions[sessionID]
	e.mu.Unlock()
	if closed {
		return errEngineClosed
	}
	if !live {
		return e.expireDetachedPermission(ctx, sessionID, permID)
	}
	return e.respondLivePermission(ctx, ms, sessionID, permID, decision)
}

func (e *SessionEngine) respondLivePermission(ctx context.Context, ms *managedSession, sessionID, permID string, decision agent.PermissionDecision) error {
	provider := ms.getProvider()
	if provider == nil {
		return ErrSessionNotFound
	}

	persistCtx := context.WithoutCancel(ctx)
	if sent, ok := e.sentPerm(permID); ok {
		err := e.cfg.Store.ResolvePermissionPrompt(persistCtx, permID, string(sent))
		if err == nil {
			e.clearSentPerm(permID)
		}
		return err
	}

	if err := provider.RespondPermission(ctx, sessionID, agent.PermissionReply{
		PermissionID: permID,
		Decision:     decision,
	}); err != nil {
		return err
	}
	e.markSentPerm(permID, decision)

	err := e.cfg.Store.ResolvePermissionPrompt(persistCtx, permID, string(decision))
	if err == nil {
		e.clearSentPerm(permID)
	}
	return err
}

func (e *SessionEngine) expireDetachedPermission(ctx context.Context, sessionID, permID string) error {
	_, err := e.cfg.Store.GetSession(ctx, sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrSessionNotFound
	}
	if err != nil {
		return err
	}
	if err := e.cfg.Store.ResolvePermissionPrompt(ctx, permID, permissionPromptExpired); err != nil {
		return err
	}
	return ErrPermissionExpired
}

type permResolve struct {
	done chan struct{}
	err  error
}

func (e *SessionEngine) beginPerm(id string) (*permResolve, bool) {
	e.permMu.Lock()
	defer e.permMu.Unlock()
	if e.permInflight == nil {
		e.permInflight = make(map[string]*permResolve)
	}
	if call, ok := e.permInflight[id]; ok {
		return call, false
	}
	call := &permResolve{done: make(chan struct{})}
	e.permInflight[id] = call
	return call, true
}

func (e *SessionEngine) finishPerm(id string, call *permResolve, err error) {
	e.permMu.Lock()
	call.err = err
	if e.permInflight[id] == call {
		delete(e.permInflight, id)
	}
	e.permMu.Unlock()
	close(call.done)
}

func (e *SessionEngine) sentPerm(id string) (agent.PermissionDecision, bool) {
	e.permMu.Lock()
	defer e.permMu.Unlock()
	decision, ok := e.permSent[id]
	return decision, ok
}

func (e *SessionEngine) markSentPerm(id string, decision agent.PermissionDecision) {
	e.permMu.Lock()
	defer e.permMu.Unlock()
	if e.permSent == nil {
		e.permSent = make(map[string]agent.PermissionDecision)
	}
	e.permSent[id] = decision
}

func (e *SessionEngine) clearSentPerm(id string) {
	e.permMu.Lock()
	defer e.permMu.Unlock()
	delete(e.permSent, id)
}
