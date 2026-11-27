package session

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	trackedEditMarker = "checkpoint-tracked-edit"
	untrackedRelPath  = "notes/scratch.txt"
	untrackedBody     = "checkpoint-untracked-edit\n"
)

type recordingSession struct {
	events chan agent.AgentEvent
	closed bool
}

type recordingProvider struct {
	mu       sync.Mutex
	sessions map[string]*recordingSession
	resumes  []agent.ResumeRequest
}

func newRecordingProvider() *recordingProvider {
	return &recordingProvider{sessions: make(map[string]*recordingSession)}
}

func (p *recordingProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs := &recordingSession{events: make(chan agent.AgentEvent, 128)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          fs.events,
	}, nil
}

func (p *recordingProvider) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *recordingProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resumes = append(p.resumes, req)
	fs := &recordingSession{events: make(chan agent.AgentEvent, 128)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          fs.events,
	}, nil
}

func (p *recordingProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *recordingProvider) Stop(_ context.Context, sessionID string) error {
	p.closeEvents(sessionID)
	return nil
}

func (p *recordingProvider) emit(sessionID string, ev agent.AgentEvent) error {
	p.mu.Lock()
	fs, ok := p.sessions[sessionID]
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("recording provider: session %q not started", sessionID)
	}
	ev.SessionID = sessionID
	fs.events <- ev
	return nil
}

func (p *recordingProvider) closeEvents(sessionID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok || fs.closed {
		return
	}
	fs.closed = true
	close(fs.events)
}

func (p *recordingProvider) resumeCalls() []agent.ResumeRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]agent.ResumeRequest, len(p.resumes))
	copy(out, p.resumes)
	return out
}

type checkpointEnv struct {
	ctx      context.Context
	st       *store.SQLiteStore
	provider *recordingProvider
	eng      *SessionEngine
}

func newCheckpointEnv(t *testing.T) *checkpointEnv {
	t.Helper()
	ctx := context.Background()
	st := openMemoryStore(t)
	repo := initGitRepo(t)
	seedProject(t, st, "proj-ckpt", repo)
	provider := newRecordingProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	return &checkpointEnv{ctx: ctx, st: st, provider: provider, eng: eng}
}

func (env *checkpointEnv) create(t *testing.T, sessionID string) store.Session {
	t.Helper()
	sess, err := env.eng.Create(env.ctx, CreateRequest{
		SessionID:   sessionID,
		ProjectID:   "proj-ckpt",
		AgentID:     "fake",
		ModelID:     "m-ckpt",
		BaseRef:     "HEAD",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create(%s): %v", sessionID, err)
	}
	if sess.WorktreePath == "" {
		t.Fatalf("Create(%s): empty worktree path", sessionID)
	}
	if sess.NativeSessionID == "" {
		t.Fatalf("Create(%s): empty native_session_id", sessionID)
	}
	return sess
}

func writeMidEdit(t *testing.T, worktree string) {
	t.Helper()
	readme := filepath.Join(worktree, "README.md")
	if err := os.WriteFile(readme, []byte("# repo\n"+trackedEditMarker+"\n"), 0o644); err != nil {
		t.Fatalf("write tracked edit: %v", err)
	}
	untracked := filepath.Join(worktree, filepath.FromSlash(untrackedRelPath))
	if err := os.MkdirAll(filepath.Dir(untracked), 0o755); err != nil {
		t.Fatalf("mkdir untracked dir: %v", err)
	}
	if err := os.WriteFile(untracked, []byte(untrackedBody), 0o644); err != nil {
		t.Fatalf("write untracked file: %v", err)
	}
}

func snapshotWorktree(t *testing.T, worktree string) vcs.Snapshot {
	t.Helper()
	snap, err := vcs.CaptureSnapshot(context.Background(), worktree, 0)
	if err != nil {
		t.Fatalf("CaptureSnapshot: %v", err)
	}
	if !containsTrackedEdit(snap.DiffPatch) {
		t.Fatalf("setup: tracked diff missing %q\n%s", trackedEditMarker, snap.DiffPatch)
	}
	if len(snap.UntrackedManifest) != 1 ||
		snap.UntrackedManifest[0].Path != untrackedRelPath ||
		snap.UntrackedManifest[0].Content != untrackedBody {
		t.Fatalf("setup: untracked manifest = %+v", snap.UntrackedManifest)
	}
	return snap
}

func containsTrackedEdit(diff string) bool {
	return strings.Contains(diff, trackedEditMarker)
}

func assertCheckpointSnapshot(t *testing.T, cp store.Checkpoint, want vcs.Snapshot, sessionID, nativeID, failureKind string) {
	t.Helper()
	if cp.SessionID != sessionID {
		t.Errorf("checkpoint session_id = %q, want %q", cp.SessionID, sessionID)
	}
	if cp.NativeSessionID != nativeID {
		t.Errorf("checkpoint native_session_id = %q, want %q", cp.NativeSessionID, nativeID)
	}
	if cp.GitHeadSHA != want.HeadSHA {
		t.Errorf("checkpoint git_head_sha = %q, want %q", cp.GitHeadSHA, want.HeadSHA)
	}
	if cp.DiffPatch != want.DiffPatch {
		t.Errorf("checkpoint diff_patch mismatch\ngot:\n%s\nwant:\n%s", cp.DiffPatch, want.DiffPatch)
	}
	var gotManifest []vcs.UntrackedFile
	if err := json.Unmarshal([]byte(cp.UntrackedManifestJSON), &gotManifest); err != nil {
		t.Fatalf("checkpoint untracked_manifest_json: %v raw=%s", err, cp.UntrackedManifestJSON)
	}
	if !reflect.DeepEqual(gotManifest, want.UntrackedManifest) {
		t.Errorf("checkpoint untracked manifest = %+v, want %+v", gotManifest, want.UntrackedManifest)
	}
	if !strings.Contains(cp.FailureReason, failureKind) {
		t.Errorf("checkpoint failure_reason = %q, want it to contain %s", cp.FailureReason, failureKind)
	}
}

func readWorktreeEdit(t *testing.T, worktree string) (readme, untracked string) {
	t.Helper()
	readmeBytes, err := os.ReadFile(filepath.Join(worktree, "README.md"))
	if err != nil {
		t.Fatalf("read tracked edit: %v", err)
	}
	untrackedBytes, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(untrackedRelPath)))
	if err != nil {
		t.Fatalf("read untracked edit: %v", err)
	}
	return string(readmeBytes), string(untrackedBytes)
}

func TestCheckpointTokenLimitSavesSnapshotAndPauses(t *testing.T) {
	env := newCheckpointEnv(t)
	sess := env.create(t, "sess-token-limit")
	writeMidEdit(t, sess.WorktreePath)
	want := snapshotWorktree(t, sess.WorktreePath)

	if err := env.provider.emit(sess.ID, agent.AgentEvent{
		Type: agent.EventError,
		Error: &agent.AgentError{
			Kind:    agent.ErrorTokenLimit,
			Message: "context length exceeded",
		},
	}); err != nil {
		t.Fatalf("emit TOKEN_LIMIT: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var got store.Session
	var cp store.Checkpoint
	var cpErr error
	for {
		if sessNow, err := env.eng.Get(env.ctx, sess.ID); err == nil {
			got = sessNow
		}
		cp, cpErr = env.st.LatestCheckpoint(env.ctx, sess.ID)
		if cpErr == nil && got.Status == string(agent.StatePausedResumable) {
			break
		}
		if got.Status != "" && got.Status != string(agent.StateRunning) && got.Status != string(agent.StatePausedResumable) {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if cpErr != nil {
		t.Errorf("missing checkpoint row after TOKEN_LIMIT: %v", cpErr)
	}
	if got.Status != string(agent.StatePausedResumable) {
		t.Errorf("status after TOKEN_LIMIT = %q, want %q", got.Status, agent.StatePausedResumable)
	}
	if t.Failed() {
		return
	}
	assertCheckpointSnapshot(t, cp, want, sess.ID, sess.NativeSessionID, string(agent.ErrorTokenLimit))
}

func TestResumeContinuesInSameWorktree(t *testing.T) {
	env := newCheckpointEnv(t)
	sess := env.create(t, "sess-resume")
	writeMidEdit(t, sess.WorktreePath)
	readmeBefore, untrackedBefore := readWorktreeEdit(t, sess.WorktreePath)
	worktree := sess.WorktreePath
	nativeID := sess.NativeSessionID

	// Reach paused_resumable without Stop, which currently removes the worktree.
	// The agent process then exits; Resume must keep this worktree and its edits.
	sub, unsub, err := env.eng.Subscribe(sess.ID)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := env.provider.emit(sess.ID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StatePausedResumable},
	}); err != nil {
		t.Fatalf("emit paused_resumable: %v", err)
	}
	waitForStatus(t, env.eng, sess.ID, agent.StatePausedResumable)
	env.provider.closeEvents(sess.ID)
	for range sub {
	}
	unsub()

	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("setup: worktree missing before Resume: %v", err)
	}

	const overridePrompt = "continue from the checkpoint"
	resumed, err := env.eng.Resume(env.ctx, sess.ID, overridePrompt)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if resumed.ID != sess.ID {
		t.Errorf("Resume session id = %q, want %q", resumed.ID, sess.ID)
	}

	got, err := env.eng.Get(env.ctx, sess.ID)
	if err != nil {
		t.Fatalf("Get after Resume: %v", err)
	}
	if got.Status != string(agent.StateRunning) {
		t.Errorf("status after Resume = %q, want %q", got.Status, agent.StateRunning)
	}
	if got.WorktreePath != worktree {
		t.Errorf("worktree after Resume = %q, want %q", got.WorktreePath, worktree)
	}
	if got.NativeSessionID != nativeID {
		t.Errorf("native_session_id after Resume = %q, want %q", got.NativeSessionID, nativeID)
	}

	readmeAfter, untrackedAfter := readWorktreeEdit(t, worktree)
	if readmeAfter != readmeBefore {
		t.Errorf("tracked edit not preserved after Resume\nbefore:\n%s\nafter:\n%s", readmeBefore, readmeAfter)
	}
	if untrackedAfter != untrackedBefore {
		t.Errorf("untracked edit not preserved after Resume\nbefore:\n%s\nafter:\n%s", untrackedBefore, untrackedAfter)
	}

	calls := env.provider.resumeCalls()
	if len(calls) != 1 {
		t.Fatalf("provider Resume calls = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.SessionID != sess.ID {
		t.Errorf("provider Resume session_id = %q, want %q", call.SessionID, sess.ID)
	}
	if call.NativeSessionID != nativeID {
		t.Errorf("provider Resume native_session_id = %q, want %q", call.NativeSessionID, nativeID)
	}
	if call.WorkDir != worktree {
		t.Errorf("provider Resume workdir = %q, want %q", call.WorkDir, worktree)
	}
	if call.OverridePrompt != overridePrompt {
		t.Errorf("provider Resume override_prompt = %q, want %q", call.OverridePrompt, overridePrompt)
	}
}

func TestStopFlushesCheckpointBeforeExit(t *testing.T) {
	env := newCheckpointEnv(t)
	sess := env.create(t, "sess-stop")
	writeMidEdit(t, sess.WorktreePath)
	want := snapshotWorktree(t, sess.WorktreePath)

	// Subscriber channels close when the session goroutine exits, so a
	// checkpoint event delivered here was flushed before that exit.
	sub, unsub, err := env.eng.Subscribe(sess.ID)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := env.eng.Stop(env.ctx, sess.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	var sawCheckpoint bool
	for ev := range sub {
		if ev.Kind == EventKindCheckpoint && ev.SessionID == sess.ID {
			sawCheckpoint = true
		}
	}
	unsub()

	if !sawCheckpoint {
		t.Errorf("Stop did not flush event.checkpoint before the session goroutine exited")
	}
	cp, cpErr := env.st.LatestCheckpoint(env.ctx, sess.ID)
	if cpErr != nil {
		t.Errorf("missing checkpoint row after Stop: %v", cpErr)
	}
	got, err := env.eng.Get(env.ctx, sess.ID)
	if err != nil {
		t.Fatalf("Get after Stop: %v", err)
	}
	if got.Status != string(agent.StatePausedResumable) {
		t.Errorf("status after Stop = %q, want %q", got.Status, agent.StatePausedResumable)
	}
	if t.Failed() {
		return
	}
	assertCheckpointSnapshot(t, cp, want, sess.ID, sess.NativeSessionID, string(agent.ErrorUserStopped))
}
