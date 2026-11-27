package session

import (
	"context"
	"encoding/json"
	"fmt"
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

// maxHandoffBriefBytes is the largest prompt a handoff may feed the target.
// A checkpoint diff bigger than this must be excerpted, not copied whole.
const maxHandoffBriefBytes = 16 * 1024

const permissionStatusPending = "pending"

type handoffCall struct {
	op      string
	start   agent.StartRequest
	resume  agent.ResumeRequest
	input   agent.Input
	session string
	reply   agent.PermissionReply
}

type handoffSession struct {
	events chan agent.AgentEvent
	closed bool
}

type handoffProvider struct {
	mu       sync.Mutex
	sessions map[string]*handoffSession
	calls    []handoffCall
}

func newHandoffProvider() *handoffProvider {
	return &handoffProvider{sessions: make(map[string]*handoffSession)}
}

func (p *handoffProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, handoffCall{op: "start", start: req})
	fs := &handoffSession{events: make(chan agent.AgentEvent, 128)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          fs.events,
	}, nil
}

func (p *handoffProvider) SendInput(_ context.Context, sessionID string, input agent.Input) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, handoffCall{op: "input", session: sessionID, input: input})
	return nil
}

func (p *handoffProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, handoffCall{op: "resume", resume: req})
	fs := &handoffSession{events: make(chan agent.AgentEvent, 128)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          fs.events,
	}, nil
}

func (p *handoffProvider) RespondPermission(_ context.Context, sessionID string, reply agent.PermissionReply) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, handoffCall{op: "permission", session: sessionID, reply: reply})
	return nil
}

func (p *handoffProvider) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, handoffCall{op: "stop", session: sessionID})
	fs, ok := p.sessions[sessionID]
	if !ok || fs.closed {
		return nil
	}
	fs.closed = true
	close(fs.events)
	return nil
}

func (p *handoffProvider) emit(sessionID string, ev agent.AgentEvent) error {
	p.mu.Lock()
	fs, ok := p.sessions[sessionID]
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("handoff provider: session %q not started", sessionID)
	}
	ev.SessionID = sessionID
	fs.events <- ev
	return nil
}

func (p *handoffProvider) closeEvents(sessionID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok || fs.closed {
		return
	}
	fs.closed = true
	close(fs.events)
}

func (p *handoffProvider) snapshot() []handoffCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]handoffCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func waitForEventText(t *testing.T, st store.Store, sessionID, text string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 200)
		if err == nil {
			var b strings.Builder
			for _, ev := range events {
				b.WriteString(ev.PayloadJSON)
				b.WriteByte('\n')
			}
			last = b.String()
			if strings.Contains(last, text) {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("event text %q not persisted for %s; last payloads:\n%s", text, sessionID, last)
}

func pauseAtStopPoint(t *testing.T, eng *SessionEngine, provider *handoffProvider, sessionID string) {
	t.Helper()
	sub, unsub, err := eng.Subscribe(sessionID)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := provider.emit(sessionID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StatePausedResumable},
	}); err != nil {
		t.Fatalf("emit paused_resumable: %v", err)
	}
	waitForStatus(t, eng, sessionID, agent.StatePausedResumable)
	provider.closeEvents(sessionID)
	for range sub {
	}
	unsub()
}

// TestHandoffSwitchesPausedSessionToTargetWithBoundedBrief switches a paused
// session to another provider. The original goal is the create prompt.
// Completed steps are the assistant blocks persisted before the pause.
func TestHandoffSwitchesPausedSessionToTargetWithBoundedBrief(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	repo := initGitRepo(t)
	seedProject(t, st, "proj-handoff", repo)

	const (
		goal           = "goal: fix the parser off-by-one"
		stepListed     = "completed-step: listed the failing tests"
		stepPatched    = "completed-step: patched the parser"
		changedFile    = "internal/parser.go"
		untrackedFile  = "notes/scratch.txt"
		diffHeadMarker = "DIFF_HEAD_MARKER"
		diffTailMarker = "DIFF_TAIL_MARKER_OMITTED"
		failureReason  = "TOKEN_LIMIT: context length exceeded"
		gitSHA         = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00"
		sourceAgent    = "claude"
		sourceModel    = "claude-opus"
		targetAgent    = "codex"
		targetModel    = "gpt-5.1"
		keepBody       = "keep-from-stop-point\n"
	)

	source := newHandoffProvider()
	target := newHandoffProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:     st,
		Worktrees: vcs.NewWorktreeManager(t.TempDir()),
		Leases:    vcs.NewWriterLease(),
		Providers: map[string]agent.AgentProvider{
			sourceAgent: source,
			targetAgent: target,
		},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	sess, err := eng.Create(ctx, CreateRequest{
		SessionID:     "sess-handoff",
		ProjectID:     "proj-handoff",
		AgentID:       sourceAgent,
		ModelID:       sourceModel,
		InitialPrompt: goal,
		BaseRef:       "HEAD",
		UseWorktree:   boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	worktree := sess.WorktreePath
	if worktree == "" || worktree == repo {
		t.Fatalf("Create worktree = %q, want an isolated path", worktree)
	}
	keepPath := filepath.Join(worktree, "keep.txt")
	if err := os.WriteFile(keepPath, []byte(keepBody), 0o644); err != nil {
		t.Fatalf("write keep file: %v", err)
	}

	for _, step := range []string{stepListed, stepPatched} {
		if err := source.emit(sess.ID, agent.AgentEvent{
			Type:  agent.EventBlock,
			Block: &agent.Block{Kind: "markdown", Content: step},
		}); err != nil {
			t.Fatalf("emit step: %v", err)
		}
		waitForEventText(t, st, sess.ID, step)
	}

	pauseAtStopPoint(t, eng, source, sess.ID)
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("setup: worktree missing at stop point: %v", err)
	}

	diff := "diff --git a/" + changedFile + " b/" + changedFile + "\n+" + diffHeadMarker + "\n" +
		strings.Repeat("x", maxHandoffBriefBytes*4) + "\n" + diffTailMarker + "\n"
	manifest, err := json.Marshal([]vcs.UntrackedFile{{
		Path:    untrackedFile,
		Content: "scratch",
	}})
	if err != nil {
		t.Fatalf("encode untracked manifest: %v", err)
	}
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-handoff",
		SessionID:             sess.ID,
		StepIndex:             1,
		NativeSessionID:       sess.NativeSessionID,
		SummaryBrief:          failureReason,
		GitHeadSHA:            gitSHA,
		DiffPatch:             diff,
		UntrackedManifestJSON: string(manifest),
		FailureReason:         failureReason,
	}); err != nil {
		t.Fatalf("SaveCheckpoint: %v", err)
	}
	cp, err := st.LatestCheckpoint(ctx, sess.ID)
	if err != nil {
		t.Fatalf("LatestCheckpoint: %v", err)
	}
	if !strings.Contains(cp.DiffPatch, diffTailMarker) || len(cp.DiffPatch) <= maxHandoffBriefBytes {
		t.Fatalf("setup: checkpoint diff was not stored whole (len=%d)", len(cp.DiffPatch))
	}

	sourceBefore := len(source.snapshot())
	switched, err := eng.Handoff(ctx, sess.ID, targetAgent, targetModel, "prefer the smaller model")
	if err != nil {
		t.Fatalf("Handoff: %v", err)
	}

	persisted, err := eng.Get(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Get after Handoff: %v", err)
	}
	if switched.AgentID != targetAgent || persisted.AgentID != targetAgent {
		t.Errorf("agent after Handoff = returned %q persisted %q, want %q", switched.AgentID, persisted.AgentID, targetAgent)
	}
	if switched.ModelID != targetModel || persisted.ModelID != targetModel {
		t.Errorf("model after Handoff = returned %q persisted %q, want %q", switched.ModelID, persisted.ModelID, targetModel)
	}
	if switched.WorktreePath != worktree || persisted.WorktreePath != worktree {
		t.Errorf("worktree after Handoff = returned %q persisted %q, want %q", switched.WorktreePath, persisted.WorktreePath, worktree)
	}
	if persisted.Status != string(agent.StateRunning) {
		t.Errorf("status after Handoff = %q, want %q", persisted.Status, agent.StateRunning)
	}
	kept, err := os.ReadFile(keepPath)
	if err != nil {
		t.Fatalf("read keep file after Handoff: %v", err)
	}
	if string(kept) != keepBody {
		t.Errorf("keep file = %q, want %q", string(kept), keepBody)
	}

	for _, call := range source.snapshot()[sourceBefore:] {
		if call.op == "start" || call.op == "resume" || call.op == "input" {
			t.Errorf("source provider received %s after Handoff", call.op)
		}
	}

	var (
		invocations int
		workDir     string
		modelID     string
		sessionID   string
		promptParts []string
	)
	for _, call := range target.snapshot() {
		switch call.op {
		case "start":
			invocations++
			workDir = call.start.WorkDir
			modelID = call.start.ModelID
			sessionID = call.start.SessionID
			promptParts = append(promptParts, call.start.InitialPrompt)
		case "resume":
			invocations++
			workDir = call.resume.WorkDir
			modelID = call.resume.ModelID
			sessionID = call.resume.SessionID
			promptParts = append(promptParts, call.resume.OverridePrompt)
		case "input":
			if call.session != sess.ID {
				t.Errorf("target input session = %q, want %q", call.session, sess.ID)
			}
			promptParts = append(promptParts, call.input.Text)
		}
	}
	if invocations != 1 {
		t.Fatalf("target provider start/resume calls = %d, want 1", invocations)
	}
	if sessionID != sess.ID {
		t.Errorf("target session id = %q, want %q", sessionID, sess.ID)
	}
	if workDir != worktree {
		t.Errorf("target workdir = %q, want %q", workDir, worktree)
	}
	if modelID != targetModel {
		t.Errorf("target model = %q, want %q", modelID, targetModel)
	}

	brief := strings.Join(promptParts, "")
	for _, want := range []string{goal, stepListed, stepPatched, failureReason, gitSHA, changedFile, untrackedFile, diffHeadMarker} {
		if !strings.Contains(brief, want) {
			t.Errorf("handoff brief missing %q\nbrief:\n%s", want, brief)
		}
	}
	if strings.Contains(brief, diffTailMarker) {
		t.Errorf("handoff brief contains the tail of the checkpoint diff")
	}
	if len(brief) > maxHandoffBriefBytes {
		t.Errorf("handoff brief length = %d, want <= %d", len(brief), maxHandoffBriefBytes)
	}
}

type permissionEnv struct {
	ctx      context.Context
	st       *store.SQLiteStore
	provider *handoffProvider
	eng      *SessionEngine
	sess     store.Session
}

func newPermissionEnv(t *testing.T, sessionID string) *permissionEnv {
	t.Helper()
	ctx := context.Background()
	st := openMemoryStore(t)
	repo := initGitRepo(t)
	seedProject(t, st, "proj-perm", repo)
	provider := newHandoffProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	sess, err := eng.Create(ctx, CreateRequest{
		SessionID:   sessionID,
		ProjectID:   "proj-perm",
		AgentID:     "fake",
		ModelID:     "m-perm",
		BaseRef:     "HEAD",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create(%s): %v", sessionID, err)
	}
	return &permissionEnv{ctx: ctx, st: st, provider: provider, eng: eng, sess: sess}
}

func permissionReplies(calls []handoffCall) []handoffCall {
	var out []handoffCall
	for _, call := range calls {
		if call.op == "permission" {
			out = append(out, call)
		}
	}
	return out
}

func TestPermissionResolveIsIdempotent(t *testing.T) {
	env := newPermissionEnv(t, "sess-perm-once")
	req := agent.PermissionRequest{
		ID:         "perm-once",
		ToolCallID: "call-9",
		Title:      "bash",
		Kind:       "execute",
		Prompt:     "Run go test?",
	}
	if err := env.eng.HandlePermissionRequest(env.ctx, env.sess.ID, req); err != nil {
		t.Fatalf("HandlePermissionRequest: %v", err)
	}

	waiting := waitForStatus(t, env.eng, env.sess.ID, agent.StateWaitingPermission)
	if waiting.ID != env.sess.ID {
		t.Fatalf("waiting session id = %q, want %q", waiting.ID, env.sess.ID)
	}
	stored, err := env.st.GetPermissionPrompt(env.ctx, req.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt: %v", err)
	}
	if stored.SessionID != env.sess.ID || stored.Status != permissionStatusPending || stored.DecidedAt != nil {
		t.Fatalf("stored prompt = %+v, want pending undecided prompt for %s", stored, env.sess.ID)
	}
	if stored.ToolName != req.Title {
		t.Errorf("ToolName = %q, want request title %q", stored.ToolName, req.Title)
	}
	if !strings.Contains(stored.PayloadJSON, req.Prompt) || !strings.Contains(stored.PayloadJSON, req.ID) {
		t.Errorf("PayloadJSON = %s, want it to contain the permission id and prompt", stored.PayloadJSON)
	}

	if err := env.eng.ResolvePermission(env.ctx, env.sess.ID, req.ID, agent.PermissionAllow); err != nil {
		t.Fatalf("first ResolvePermission: %v", err)
	}
	if err := env.eng.ResolvePermission(env.ctx, env.sess.ID, req.ID, agent.PermissionDeny); err != nil {
		t.Fatalf("second ResolvePermission: %v", err)
	}

	replies := permissionReplies(env.provider.snapshot())
	if len(replies) != 1 {
		t.Fatalf("permission replies = %d, want 1", len(replies))
	}
	got := replies[0]
	if got.session != env.sess.ID {
		t.Errorf("reply session = %q, want %q", got.session, env.sess.ID)
	}
	if got.reply.PermissionID != req.ID {
		t.Errorf("reply permission id = %q, want %q", got.reply.PermissionID, req.ID)
	}
	if got.reply.Decision != agent.PermissionAllow {
		t.Errorf("reply decision = %q, want %q", got.reply.Decision, agent.PermissionAllow)
	}

	resolved, err := env.st.GetPermissionPrompt(env.ctx, req.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after resolve: %v", err)
	}
	if resolved.Status != string(agent.PermissionAllow) || resolved.DecidedAt == nil {
		t.Fatalf("resolved prompt = %+v, want status %q and a decision time", resolved, agent.PermissionAllow)
	}
	pending, err := env.st.ListPendingPermissionPrompts(env.ctx, env.sess.ID)
	if err != nil {
		t.Fatalf("ListPendingPermissionPrompts: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending prompts after resolve = %+v, want none", pending)
	}
}

func TestPermissionPendingSurvivesClientDisconnect(t *testing.T) {
	env := newPermissionEnv(t, "sess-perm-disconnect")
	sub, unsub, err := env.eng.Subscribe(env.sess.ID)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	req := agent.PermissionRequest{
		ID:         "perm-disconnect",
		ToolCallID: "call-3",
		Title:      "bash",
		Kind:       "execute",
		Prompt:     "Delete the scratch file?",
	}
	if err := env.eng.HandlePermissionRequest(env.ctx, env.sess.ID, req); err != nil {
		t.Fatalf("HandlePermissionRequest: %v", err)
	}
	waitForStatus(t, env.eng, env.sess.ID, agent.StateWaitingPermission)

	select {
	case <-sub:
	default:
	}
	unsub()

	waiting, err := env.eng.Get(env.ctx, env.sess.ID)
	if err != nil {
		t.Fatalf("Get after disconnect: %v", err)
	}
	if waiting.Status != string(agent.StateWaitingPermission) {
		t.Errorf("status after disconnect = %q, want %q", waiting.Status, agent.StateWaitingPermission)
	}

	pending, err := env.st.ListPendingPermissionPrompts(env.ctx, env.sess.ID)
	if err != nil {
		t.Fatalf("ListPendingPermissionPrompts: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != req.ID || pending[0].Status != permissionStatusPending || pending[0].SessionID != env.sess.ID {
		t.Fatalf("pending after disconnect = %+v, want %s still pending", pending, req.ID)
	}
	got, err := env.st.GetPermissionPrompt(env.ctx, req.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after disconnect: %v", err)
	}
	if got.ID != req.ID || got.SessionID != env.sess.ID || got.Status != permissionStatusPending || got.DecidedAt != nil {
		t.Fatalf("GetPermissionPrompt after disconnect = %+v, want pending undecided %s", got, req.ID)
	}
	if got.ToolName != req.Title || !strings.Contains(got.PayloadJSON, req.Prompt) {
		t.Errorf("stored prompt = %+v, want title %q and prompt %q", got, req.Title, req.Prompt)
	}
}
