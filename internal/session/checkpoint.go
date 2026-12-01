package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func isRecoverableFailure(kind agent.ErrorKind) bool {
	switch kind {
	case agent.ErrorTokenLimit, agent.ErrorRateLimited, agent.ErrorNetwork, agent.ErrorProcessCrash, agent.ErrorUserStopped:
		return true
	default:
		return false
	}
}

func failureReasonText(kind agent.ErrorKind, message string) string {
	if message == "" {
		return string(kind)
	}
	return string(kind) + ": " + message
}

func (ms *managedSession) nextCheckpointStep() int {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	ms.checkpointStep++
	return ms.checkpointStep
}

func (e *SessionEngine) saveFailureCheckpoint(ctx context.Context, ms *managedSession, kind agent.ErrorKind, message string) error {
	if e.cfg.Store == nil {
		return fmt.Errorf("session: store is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	workDir := ms.workDir
	if workDir == "" {
		workDir = ms.projectPath
	}
	var snap vcs.Snapshot
	if hasGitHead(ctx, workDir) {
		var err error
		snap, err = vcs.CaptureSnapshot(ctx, workDir, 0)
		if err != nil {
			return err
		}
	}

	manifest := snap.UntrackedManifest
	if manifest == nil {
		manifest = []vcs.UntrackedFile{}
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("session: encode untracked manifest: %w", err)
	}

	id, err := newCheckpointID()
	if err != nil {
		return err
	}
	nativeID := ""
	if ms.handle != nil {
		nativeID = ms.handle.NativeSessionID
	}
	reason := failureReasonText(kind, message)
	cp := store.Checkpoint{
		ID:                    id,
		SessionID:             ms.id,
		StepIndex:             ms.nextCheckpointStep(),
		NativeSessionID:       nativeID,
		SummaryBrief:          reason,
		GitHeadSHA:            snap.HeadSHA,
		DiffPatch:             snap.DiffPatch,
		UntrackedManifestJSON: string(manifestJSON),
		FailureReason:         reason,
	}
	if err := e.cfg.Store.SaveCheckpoint(ctx, cp); err != nil {
		return err
	}
	e.emitCheckpointEvents(ctx, ms, cp, kind, message)
	return nil
}

func (e *SessionEngine) emitCheckpointEvents(ctx context.Context, ms *managedSession, cp store.Checkpoint, kind agent.ErrorKind, message string) {
	payload, err := json.Marshal(struct {
		CheckpointID  string `json:"checkpoint_id"`
		FailureReason string `json:"failure_reason,omitempty"`
		GitHeadSHA    string `json:"git_head_sha,omitempty"`
	}{
		CheckpointID:  cp.ID,
		FailureReason: cp.FailureReason,
		GitHeadSHA:    cp.GitHeadSHA,
	})
	if err != nil {
		payload = []byte("{}")
	}
	e.publishLive(ctx, ms, EventKindCheckpoint, string(payload), agent.AgentEvent{
		Type:            agent.EventType(EventKindCheckpoint),
		SessionID:       ms.id,
		NativeSessionID: cp.NativeSessionID,
	})

	statusEv := agent.AgentEvent{
		Type:            agent.EventStatus,
		SessionID:       ms.id,
		NativeSessionID: cp.NativeSessionID,
		Status: &agent.Status{
			State:     agent.StatePausedResumable,
			Message:   message,
			ErrorKind: kind,
		},
	}
	e.publishLive(ctx, ms, string(agent.EventStatus), encodeEventPayload(statusEv), statusEv)
}

func newCheckpointID() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("session: checkpoint id: %w", err)
	}
	return "cp-" + hex.EncodeToString(buf[:]), nil
}
