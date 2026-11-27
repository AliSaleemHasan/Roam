package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const permissionPromptPending = "pending"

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

	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("session: encode permission request: %w", err)
	}
	if err := e.cfg.Store.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID:          req.ID,
		SessionID:   sessionID,
		ToolName:    req.Title,
		PayloadJSON: string(payload),
		Status:      permissionPromptPending,
	}); err != nil {
		return err
	}
	return e.transitionState(ctx, ms, agent.StateWaitingPermission)
}

// ResolvePermission delivers decision to the waiting agent once.
// A second call for the same perm_id keeps the first decision and does not reply again.
func (e *SessionEngine) ResolvePermission(ctx context.Context, sessionID, permID string, decision agent.PermissionDecision) error {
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

	if err := e.cfg.Store.ResolvePermissionPrompt(ctx, permID, string(decision)); err != nil {
		return err
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errEngineClosed
	}
	ms, live := e.sessions[sessionID]
	e.mu.Unlock()
	if !live || ms.provider == nil {
		return ErrSessionNotFound
	}
	return ms.provider.RespondPermission(ctx, sessionID, agent.PermissionReply{
		PermissionID: permID,
		Decision:     decision,
	})
}
