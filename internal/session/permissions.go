package session

import (
	"context"

	"github.com/AliSaleemHasan/roam/internal/agent"
)

// HandlePermissionRequest stores req on permission_prompts and moves the
// session to waiting_permission. ToolName is req.Title, status is pending,
// and PayloadJSON is the JSON permission request.
func (e *SessionEngine) HandlePermissionRequest(ctx context.Context, sessionID string, req agent.PermissionRequest) error {
	return errNotImplemented
}

// ResolvePermission delivers decision to the waiting agent once.
// A second call for the same perm_id keeps the first decision and does not reply again.
func (e *SessionEngine) ResolvePermission(ctx context.Context, sessionID, permID string, decision agent.PermissionDecision) error {
	return errNotImplemented
}
