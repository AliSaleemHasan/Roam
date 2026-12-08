package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	storedBriefPrefix = "STORED_CHECKPOINT_BRIEF_PREFIX"
	storedBriefMarker = "STORED_CHECKPOINT_BRIEF_MARKER"
	storedBriefTail   = "STORED_CHECKPOINT_BRIEF_TAIL"
	storedBriefLimit  = 16 * 1024
)

func TestLiveResumeStartsOnceWhenProviderDoubleReturnsCapabilityUnsupportedBecauseRealBinaryCannotAdvertiseNeither(t *testing.T) {
	assertFreshStartFromTypedResumeError(t, true, &agent.AgentError{
		Kind:    agent.ErrorKind("CAPABILITY_UNSUPPORTED"),
		Message: "session resume is not supported",
	}, "native-fresh-unsupported")
}

func TestLiveResumeStartsOnceAndSavesNativeIDWhenProviderReturnsSessionGone(t *testing.T) {
	assertFreshStartFromTypedResumeError(t, true, &agent.AgentError{
		Kind:    agent.ErrorKind("SESSION_GONE"),
		Message: "native session is gone",
	}, "native-fresh-gone")
}

func TestLiveResumeReturnsSpawnFailureWithoutStarting(t *testing.T) {
	spawnErr := &agent.AgentError{
		Kind:    agent.ErrorProcessCrash,
		Message: "failed to start ACP subprocess",
	}
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredResumeDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	sess := createPausedLiveSession(t, eng, project)
	provider.resumeErr = spawnErr
	before := len(provider.startCalls())
	_, err := eng.Resume(ctx, sess.ID, "continue")
	if got := len(provider.startCalls()); got != before {
		t.Fatalf("StartSession calls = %d, want %d", got, before)
	}
	var agentErr *agent.AgentError
	if !errors.As(err, &agentErr) || agentErr.Kind != spawnErr.Kind || agentErr.Message != spawnErr.Message {
		t.Fatalf("Resume err = %v, want spawn failure %v", err, spawnErr)
	}
}

func TestStoredRowOfAnyStatusResumesToRunningWhenEngineMapIsEmpty(t *testing.T) {
	statuses := []string{
		string(agent.StatePausedResumable),
		string(agent.StateCompleted),
		string(agent.StateFailed),
		string(agent.StateRunning),
	}
	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()
			st, project := openStoredResumeStore(t)
			provider := newStoredResumeDouble()
			eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{
				"agy":   provider,
				"codex": provider,
			})
			const sessionID = "sess-stored"
			const nativeID = "native-stored"
			insertStoredSession(t, st, storedSessionRow{
				ID:        sessionID,
				ProjectID: "proj-stored",
				AgentID:   "agy",
				ModelID:   "m1",
				Worktree:  project,
				Status:    status,
				NativeID:  nativeID,
			})
			if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
				t.Fatalf("Subscribe before Resume = %v, want no map entry in the new process", err)
			}
			resumed, err := eng.Resume(ctx, sessionID, "continue")
			if err != nil {
				t.Fatalf("Resume: %v", err)
			}
			if resumed.ID != sessionID {
				t.Fatalf("resumed id = %q, want %q", resumed.ID, sessionID)
			}
			if resumed.Status != string(agent.StateRunning) {
				t.Fatalf("status = %q, want %q", resumed.Status, agent.StateRunning)
			}
			got, err := eng.Get(ctx, sessionID)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if got.Status != string(agent.StateRunning) || got.NativeSessionID != nativeID {
				t.Fatalf("stored session = status %q native %q, want running %q", got.Status, got.NativeSessionID, nativeID)
			}
			resumes := provider.resumeCalls()
			if len(resumes) != 1 || resumes[0].NativeSessionID != nativeID || resumes[0].SessionID != sessionID {
				t.Fatalf("provider Resume calls = %+v, want one call with %s", resumes, nativeID)
			}
			if starts := provider.startCalls(); len(starts) != 0 {
				t.Fatalf("StartSession calls = %d, want 0 when Resume keeps the native id", len(starts))
			}
		})
	}
}

func TestStoredResumeCallsTheSharedProviderForEveryAgentID(t *testing.T) {
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredResumeDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{
		"agy":   provider,
		"codex": provider,
	})
	insertStoredSession(t, st, storedSessionRow{
		ID: "sess-agy", ProjectID: "proj-stored", AgentID: "agy", ModelID: "m-agy",
		Worktree: project, Status: string(agent.StatePausedResumable), NativeID: "native-agy",
	})
	insertStoredSession(t, st, storedSessionRow{
		ID: "sess-codex", ProjectID: "proj-stored", AgentID: "codex", ModelID: "m-codex",
		Worktree: project, Status: string(agent.StateCompleted), NativeID: "native-codex",
	})
	insertStoredSession(t, st, storedSessionRow{
		ID: "sess-idle", ProjectID: "proj-stored", AgentID: "agy", ModelID: "m-agy",
		Worktree: project, Status: string(agent.StateFailed), NativeID: "native-idle",
	})
	if calls := provider.allCalls(); len(calls) != 0 {
		t.Fatalf("provider calls at boot = %+v, want none", calls)
	}
	for _, id := range []string{"sess-agy", "sess-codex", "sess-idle"} {
		if _, _, err := eng.Subscribe(id); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("Subscribe(%s) before Resume = %v, want no map entry", id, err)
		}
	}

	if _, err := eng.Resume(ctx, "sess-agy", ""); err != nil {
		t.Fatalf("Resume(sess-agy): %v", err)
	}
	if _, err := eng.Resume(ctx, "sess-codex", ""); err != nil {
		t.Fatalf("Resume(sess-codex): %v", err)
	}
	resumes := provider.resumeCalls()
	if len(resumes) != 2 {
		t.Fatalf("provider Resume calls = %+v, want sess-agy and sess-codex", resumes)
	}
	got := map[string]string{}
	for _, call := range resumes {
		got[call.SessionID] = call.NativeSessionID
	}
	if got["sess-agy"] != "native-agy" || got["sess-codex"] != "native-codex" {
		t.Fatalf("Resume native ids = %v, want agy native-agy and codex native-codex", got)
	}
	for _, call := range provider.allCalls() {
		if call.session == "sess-idle" {
			t.Fatalf("idle stored row was started at boot or by the other resumes: %+v", provider.allCalls())
		}
	}
	idle, err := eng.Get(ctx, "sess-idle")
	if err != nil {
		t.Fatalf("Get idle: %v", err)
	}
	if idle.Status != string(agent.StateFailed) || idle.NativeSessionID != "native-idle" {
		t.Fatalf("idle session = status %q native %q, want failed native-idle", idle.Status, idle.NativeSessionID)
	}
}

func TestStoredResumeStartsOnceWhenProviderDoubleReturnsCapabilityUnsupportedBecauseRealBinaryCannotAdvertiseNeither(t *testing.T) {
	assertFreshStartFromTypedResumeError(t, false, &agent.AgentError{
		Kind:    agent.ErrorKind("CAPABILITY_UNSUPPORTED"),
		Message: "session resume is not supported",
	}, "native-fresh-unsupported")
}

func TestStoredResumeStartsOnceAndSavesNativeIDWhenProviderReturnsSessionGone(t *testing.T) {
	assertFreshStartFromTypedResumeError(t, false, &agent.AgentError{
		Kind:    agent.ErrorKind("SESSION_GONE"),
		Message: "native session is gone",
	}, "native-fresh-gone")
}

func TestStoredResumeReturnsSpawnFailureWithoutStarting(t *testing.T) {
	spawnErr := &agent.AgentError{
		Kind:    agent.ErrorProcessCrash,
		Message: "failed to start ACP subprocess",
	}
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredResumeDouble()
	provider.resumeErr = spawnErr
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	insertStoredSession(t, st, storedSessionRow{
		ID: "sess-spawn", ProjectID: "proj-stored", AgentID: "agy", ModelID: "m1",
		Worktree: project, Status: string(agent.StateRunning), NativeID: "native-spawn",
		Summary: storedBriefPrefix,
	})
	before := len(provider.startCalls())
	_, err := eng.Resume(ctx, "sess-spawn", "continue")
	if got := len(provider.startCalls()); got != before {
		t.Fatalf("StartSession calls = %d, want %d", got, before)
	}
	var agentErr *agent.AgentError
	if !errors.As(err, &agentErr) || agentErr.Kind != spawnErr.Kind || agentErr.Message != spawnErr.Message {
		t.Fatalf("Resume err = %v, want spawn failure %v", err, spawnErr)
	}
}

func assertFreshStartFromTypedResumeError(t *testing.T, live bool, resumeErr *agent.AgentError, freshNative string) {
	t.Helper()
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredResumeDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	summary, marker, tail := longCheckpointBrief()
	const override = "continue-stored-session"
	var sessionID, nativeID string
	if live {
		sess := createPausedLiveSession(t, eng, project)
		sessionID = sess.ID
		nativeID = sess.NativeSessionID
		if err := st.SaveCheckpoint(ctx, store.Checkpoint{
			ID:                    "cp-live-brief",
			SessionID:             sessionID,
			StepIndex:             50,
			NativeSessionID:       nativeID,
			SummaryBrief:          summary,
			UntrackedManifestJSON: "[]",
			CreatedAt:             time.Now().Unix() + 3600,
		}); err != nil {
			t.Fatalf("save checkpoint: %v", err)
		}
	} else {
		sessionID = "sess-fresh"
		nativeID = "native-stored"
		insertStoredSession(t, st, storedSessionRow{
			ID: sessionID, ProjectID: "proj-stored", AgentID: "agy", ModelID: "m1",
			Worktree: project, Status: string(agent.StatePausedResumable), NativeID: nativeID,
			Summary: summary,
		})
		if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("Subscribe before Resume = %v, want no map entry", err)
		}
	}
	provider.resumeErr = resumeErr
	provider.freshNative = freshNative
	beforeStarts := len(provider.startCalls())
	beforeResumes := len(provider.resumeCalls())
	resumed, err := eng.Resume(ctx, sessionID, override)
	starts := provider.startCalls()[beforeStarts:]
	resumes := provider.resumeCalls()[beforeResumes:]
	if len(resumes) != 1 || resumes[0].NativeSessionID != nativeID {
		t.Fatalf("provider Resume calls = %+v, want one call with native id %s", resumes, nativeID)
	}
	if len(starts) != 1 {
		t.Fatalf("StartSession calls = %d, want 1; Resume err = %v", len(starts), err)
	}
	prompt := starts[0].InitialPrompt
	if !strings.Contains(prompt, storedBriefPrefix) {
		t.Fatalf("StartSession prompt missing checkpoint brief %q\nprompt:\n%s", storedBriefPrefix, prompt)
	}
	if !strings.Contains(prompt, marker) {
		t.Fatalf("StartSession prompt missing checkpoint brief marker %q inside the 16KiB bound\nprompt:\n%s", marker, prompt)
	}
	if strings.Contains(prompt, tail) {
		t.Fatalf("StartSession prompt contains the checkpoint brief past the 16KiB bound")
	}
	if !strings.Contains(prompt, override) {
		t.Fatalf("StartSession prompt missing override %q\nprompt:\n%s", override, prompt)
	}
	if len(prompt) > storedBriefLimit+len(override)+64 {
		t.Fatalf("StartSession prompt length = %d, want the brief bounded by %d", len(prompt), storedBriefLimit)
	}
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if resumed.ID != sessionID || resumed.Status != string(agent.StateRunning) || resumed.NativeSessionID != freshNative {
		t.Fatalf("resumed = id %q status %q native %q, want %s running %s", resumed.ID, resumed.Status, resumed.NativeSessionID, sessionID, freshNative)
	}
	got, getErr := eng.Get(ctx, sessionID)
	if getErr != nil {
		t.Fatalf("Get: %v", getErr)
	}
	if got.NativeSessionID != freshNative || got.Status != string(agent.StateRunning) {
		t.Fatalf("stored session = status %q native %q, want running %s", got.Status, got.NativeSessionID, freshNative)
	}
}

type storedSessionRow struct {
	ID, ProjectID, AgentID, ModelID, Worktree, Status, NativeID, Summary string
}

func insertStoredSession(t *testing.T, st *store.SQLiteStore, row storedSessionRow) {
	t.Helper()
	ctx := context.Background()
	if err := st.CreateSession(ctx, store.Session{
		ID:              row.ID,
		ProjectID:       row.ProjectID,
		AgentID:         row.AgentID,
		ModelID:         row.ModelID,
		WorktreePath:    row.Worktree,
		Status:          row.Status,
		NativeSessionID: row.NativeID,
	}); err != nil {
		t.Fatalf("create session %s: %v", row.ID, err)
	}
	if row.Summary == "" {
		return
	}
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-" + row.ID,
		SessionID:             row.ID,
		StepIndex:             1,
		NativeSessionID:       row.NativeID,
		SummaryBrief:          row.Summary,
		UntrackedManifestJSON: "[]",
	}); err != nil {
		t.Fatalf("save checkpoint %s: %v", row.ID, err)
	}
}

func openStoredResumeStore(t *testing.T) (*store.SQLiteStore, string) {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	st, err := store.Open(context.Background(), filepath.Join(root, "roam.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.CreateProject(context.Background(), store.Project{
		ID:      "proj-stored",
		Name:    "stored",
		Path:    project,
		VCSType: "git",
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	return st, project
}

func newStoredResumeEngine(t *testing.T, st *store.SQLiteStore, providers map[string]agent.AgentProvider) *SessionEngine {
	t.Helper()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     providers,
		FlushInterval: 20 * time.Millisecond,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	return eng
}

func createPausedLiveSession(t *testing.T, eng *SessionEngine, project string) store.Session {
	t.Helper()
	useWorktree := false
	sess, err := eng.Create(context.Background(), CreateRequest{
		SessionID:     "sess-live",
		ProjectID:     "proj-stored",
		AgentID:       "agy",
		ModelID:       "m1",
		InitialPrompt: "find the bug",
		UseWorktree:   &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.WorktreePath != "" && sess.WorktreePath != project {
		t.Fatalf("live worktree = %q, want project %q", sess.WorktreePath, project)
	}
	if err := eng.Stop(context.Background(), sess.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	got, err := eng.Get(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("Get after Stop: %v", err)
	}
	if got.Status != string(agent.StatePausedResumable) {
		t.Fatalf("status after Stop = %q, want %q", got.Status, agent.StatePausedResumable)
	}
	return got
}

func longCheckpointBrief() (summary, marker, tail string) {
	marker = storedBriefMarker
	tail = storedBriefTail
	// Marker occupies the last bytes inside the 16KiB handoff bound. Tail starts past that bound.
	pad := storedBriefLimit - len(storedBriefPrefix) - len(marker)
	summary = storedBriefPrefix + strings.Repeat("x", pad) + marker + strings.Repeat("x", 4*1024) + tail
	return summary, marker, tail
}

type storedResumeCall struct {
	op      string
	session string
	start   agent.StartRequest
	resume  agent.ResumeRequest
}

type storedResumeRun struct {
	events chan agent.AgentEvent
	closed bool
}

type storedResumeDouble struct {
	mu          sync.Mutex
	calls       []storedResumeCall
	runs        map[string]*storedResumeRun
	resumeErr   error
	freshNative string
}

func newStoredResumeDouble() *storedResumeDouble {
	return &storedResumeDouble{runs: make(map[string]*storedResumeRun)}
}

func (p *storedResumeDouble) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedResumeCall{op: "start", session: req.SessionID, start: req})
	run := &storedResumeRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	native := p.freshNative
	if native == "" {
		native = "native-" + req.SessionID
	}
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: native,
		Events:          run.events,
	}, nil
}

func (p *storedResumeDouble) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *storedResumeDouble) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedResumeCall{op: "resume", session: req.SessionID, resume: req})
	if p.resumeErr != nil {
		return nil, p.resumeErr
	}
	run := &storedResumeRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *storedResumeDouble) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *storedResumeDouble) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	run, ok := p.runs[sessionID]
	if !ok || run.closed {
		return nil
	}
	run.closed = true
	close(run.events)
	return nil
}

func (p *storedResumeDouble) allCalls() []storedResumeCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]storedResumeCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *storedResumeDouble) startCalls() []agent.StartRequest {
	var out []agent.StartRequest
	for _, call := range p.allCalls() {
		if call.op == "start" {
			out = append(out, call.start)
		}
	}
	return out
}

func (p *storedResumeDouble) resumeCalls() []agent.ResumeRequest {
	var out []agent.ResumeRequest
	for _, call := range p.allCalls() {
		if call.op == "resume" {
			out = append(out, call.resume)
		}
	}
	return out
}
