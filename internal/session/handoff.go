package session

import (
	"context"
	"errors"

	"github.com/AliSaleemHasan/roam/internal/store"
)

// errNotImplemented marks handoff and permission behavior that is not built yet.
var errNotImplemented = errors.New("session: not implemented")

// CompileHandoffBrief builds the bounded prompt handed to a replacement model.
// The brief includes the goal, completed steps, and checkpoint fields, and it
// excerpts a checkpoint diff instead of copying it whole.
func CompileHandoffBrief(cp store.Checkpoint, goal string, recentSteps []string) (string, error) {
	return "", errNotImplemented
}

// Handoff switches a paused_resumable session onto targetAgentID and targetModelID
// and resumes it in the same worktree. The target provider is fed CompileHandoffBrief.
func (e *SessionEngine) Handoff(ctx context.Context, sessionID, targetAgentID, targetModelID, note string) (store.Session, error) {
	return store.Session{}, errNotImplemented
}
