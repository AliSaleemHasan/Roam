package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const (
	storedHandoffPreviousAgent  = "agy"
	storedHandoffTargetAgent    = "codex"
	storedHandoffTargetModel    = "m-target"
	storedHandoffPreviousNative = "native-previous-stored"
	storedHandoffFreshNative    = "native-target-fresh"
	storedHandoffFailure        = "STORED_HANDOFF_FAILURE_REASON"
	storedHandoffSHA            = "storedsha00000000000000000000000000000000"
	storedHandoffFile           = "internal/stored_handoff.go"
	storedHandoffUntracked      = "notes/stored-handoff.txt"
	storedHandoffStep           = "completed-step: stored the checkpoint"
	storedHandoffNote           = "switch the stored model"
)

// previous and target are provider doubles so the test can see that the target
// starts new and does not receive the previous native id.
func TestStoredPausedHandoffOnFreshEngineStartsTargetProviderDoubleNewWithoutPreviousNativeID(t *testing.T) {
	assertStoredHandoffStartsTargetNew(t, agent.StatePausedResumable, "sess-stored-paused")
}

func TestStoredCompletedHandoffOnFreshEngineStartsTargetProviderDoubleNewWithoutPreviousNativeID(t *testing.T) {
	assertStoredHandoffStartsTargetNew(t, agent.StateCompleted, "sess-stored-completed")
}

func TestLiveRunningHandoffStaysInvalidStateTransition(t *testing.T) {
	ctx := context.Background()
	st, _ := openStoredResumeStore(t)
	previous := newStoredResumeDouble()
	target := newStoredResumeDouble()
	target.freshNative = storedHandoffFreshNative
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{
		storedHandoffPreviousAgent: previous,
		storedHandoffTargetAgent:   target,
	})
	useWorktree := false
	sess, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-live-running",
		ProjectID:   "proj-stored",
		AgentID:     storedHandoffPreviousAgent,
		ModelID:     "m-prev",
		UseWorktree: &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.Status != string(agent.StateRunning) {
		t.Fatalf("status after Create = %q, want %q", sess.Status, agent.StateRunning)
	}

	before := len(target.allCalls())
	_, err = eng.Handoff(ctx, sess.ID, storedHandoffTargetAgent, storedHandoffTargetModel, storedHandoffNote)
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Handoff err = %v, want %v", err, ErrInvalidTransition)
	}
	if got := target.allCalls(); len(got) != before {
		t.Fatalf("target provider calls while running = %+v, want none", got[before:])
	}
}

func assertStoredHandoffStartsTargetNew(t *testing.T, status agent.SessionState, sessionID string) {
	t.Helper()
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	worktree := filepath.Join(project, "session-folder")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir session folder: %v", err)
	}
	// previous and target are provider doubles. The target must start new in the
	// stored work directory and must not receive the previous native id.
	previous := newStoredResumeDouble()
	target := newStoredResumeDouble()
	target.freshNative = storedHandoffFreshNative
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{
		storedHandoffPreviousAgent: previous,
		storedHandoffTargetAgent:   target,
	})
	insertStoredHandoffRow(t, st, sessionID, status, worktree)
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Subscribe before Handoff = %v, want no map entry on the fresh engine", err)
	}

	switched, err := eng.Handoff(ctx, sessionID, storedHandoffTargetAgent, storedHandoffTargetModel, storedHandoffNote)
	if err != nil {
		t.Fatalf("Handoff of stored %s row on a fresh engine = %v, want the target started", status, err)
	}
	assertSwitchedOffPreviousNative(t, eng, switched, sessionID, worktree)
	assertTargetStartedNewWithoutPreviousNative(t, previous, target, sessionID, worktree)
}

func assertSwitchedOffPreviousNative(t *testing.T, eng *SessionEngine, switched store.Session, sessionID, worktree string) {
	t.Helper()
	got, err := eng.Get(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	for _, sess := range []store.Session{switched, got} {
		if sess.ID != sessionID {
			t.Errorf("session id = %q, want %q", sess.ID, sessionID)
		}
		if sess.AgentID != storedHandoffTargetAgent || sess.ModelID != storedHandoffTargetModel {
			t.Errorf("agent/model = %s/%s, want %s/%s", sess.AgentID, sess.ModelID, storedHandoffTargetAgent, storedHandoffTargetModel)
		}
		if sess.Status != string(agent.StateRunning) {
			t.Errorf("status = %q, want %q", sess.Status, agent.StateRunning)
		}
		if sess.WorktreePath != worktree {
			t.Errorf("worktree = %q, want %q", sess.WorktreePath, worktree)
		}
		if sess.NativeSessionID != storedHandoffFreshNative {
			t.Errorf("native id = %q, want the new id %q from the target start, not %q", sess.NativeSessionID, storedHandoffFreshNative, storedHandoffPreviousNative)
		}
	}
}

func assertTargetStartedNewWithoutPreviousNative(t *testing.T, previous, target *storedResumeDouble, sessionID, worktree string) {
	t.Helper()
	for _, call := range previous.resumeCalls() {
		if call.NativeSessionID == storedHandoffPreviousNative {
			t.Errorf("previous provider Resume received the previous native id %s", storedHandoffPreviousNative)
		}
	}
	if starts := previous.startCalls(); len(starts) != 0 {
		t.Errorf("previous provider StartSession calls = %d, want 0", len(starts))
	}
	for _, call := range target.resumeCalls() {
		if call.NativeSessionID == storedHandoffPreviousNative {
			t.Errorf("target Resume was called with the previous native id %s; StartSession is the call", storedHandoffPreviousNative)
		}
	}
	starts := target.startCalls()
	if len(starts) != 1 {
		t.Fatalf("target StartSession calls = %d, want 1", len(starts))
	}
	start := starts[0]
	if start.SessionID != sessionID {
		t.Errorf("target session id = %q, want %q", start.SessionID, sessionID)
	}
	if start.WorkDir != worktree {
		t.Errorf("target workdir = %q, want %q", start.WorkDir, worktree)
	}
	if start.ModelID != storedHandoffTargetModel {
		t.Errorf("target model = %q, want %q", start.ModelID, storedHandoffTargetModel)
	}
	for _, want := range []string{
		storedHandoffFailure,
		storedHandoffSHA,
		storedHandoffFile,
		storedHandoffUntracked,
		storedHandoffStep,
		storedHandoffNote,
	} {
		if !strings.Contains(start.InitialPrompt, want) {
			t.Errorf("target StartSession prompt missing %q\nprompt:\n%s", want, start.InitialPrompt)
		}
	}
}

func insertStoredHandoffRow(t *testing.T, st *store.SQLiteStore, sessionID string, status agent.SessionState, worktree string) {
	t.Helper()
	ctx := context.Background()
	if err := st.CreateSession(ctx, store.Session{
		ID:              sessionID,
		ProjectID:       "proj-stored",
		AgentID:         storedHandoffPreviousAgent,
		ModelID:         "m-prev",
		WorktreePath:    worktree,
		Status:          string(status),
		NativeSessionID: storedHandoffPreviousNative,
	}); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
	payload, err := json.Marshal(agent.Block{Kind: "markdown", Content: storedHandoffStep})
	if err != nil {
		t.Fatalf("encode completed step: %v", err)
	}
	if _, err := st.AppendEvents(ctx, []store.Event{{
		SessionID:   sessionID,
		Seq:         1,
		Kind:        string(agent.EventBlock),
		PayloadJSON: string(payload),
	}}); err != nil {
		t.Fatalf("append completed step: %v", err)
	}
	diff := "diff --git a/" + storedHandoffFile + " b/" + storedHandoffFile + "\n+kept\n"
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-" + sessionID,
		SessionID:             sessionID,
		StepIndex:             1,
		NativeSessionID:       storedHandoffPreviousNative,
		SummaryBrief:          storedHandoffFailure,
		GitHeadSHA:            storedHandoffSHA,
		DiffPatch:             diff,
		UntrackedManifestJSON: `[{"path":"` + storedHandoffUntracked + `"}]`,
		FailureReason:         storedHandoffFailure,
	}); err != nil {
		t.Fatalf("save checkpoint %s: %v", sessionID, err)
	}
}
