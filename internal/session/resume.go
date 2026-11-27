package session

import (
	"context"
	"errors"

	"github.com/AliSaleemHasan/roam/internal/store"
)

// errResumeNotImplemented is returned until native same-agent resume exists.
var errResumeNotImplemented = errors.New("session: resume not implemented")

// Resume continues sessionID in its existing worktree.
// overridePrompt is forwarded to the same agent when non-empty.
// native_session_id is restored when the session already has one.
func (e *SessionEngine) Resume(ctx context.Context, sessionID, overridePrompt string) (store.Session, error) {
	return store.Session{}, errResumeNotImplemented
}
