package session

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const expiredPermissionDetail = "This permission expired. Send a message to continue."

func TestResolveStoredPermissionOnFreshEngineExpiresAndSkipsProvider(t *testing.T) {
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredPermissionDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	const sessionID = "sess-stored-perm"
	const permID = "perm-stored"
	insertStoredSession(t, st, storedSessionRow{
		ID: sessionID, ProjectID: "proj-stored", AgentID: "agy", ModelID: "m1",
		Worktree: project, Status: string(agent.StateWaitingPermission), NativeID: "native-stored-perm",
	})
	if err := st.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID: permID, SessionID: sessionID, ToolName: "bash",
		PayloadJSON: `{"id":"perm-stored","title":"bash","prompt":"Run the tests?"}`,
		Status:      "pending",
	}); err != nil {
		t.Fatalf("CreatePermissionPrompt: %v", err)
	}
	if _, err := eng.Get(ctx, sessionID); err != nil {
		t.Fatalf("Get(%s) = %v, want the stored row", sessionID, err)
	}
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Subscribe = %v, want no map entry on the fresh engine", err)
	}
	before, err := st.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt: %v", err)
	}
	if before.Status != "pending" || before.SessionID != sessionID {
		t.Fatalf("prompt before resolve = %+v, want pending for %s", before, sessionID)
	}

	err = eng.ResolvePermission(ctx, sessionID, permID, agent.PermissionAllow)
	if err == nil || errors.Is(err, ErrSessionNotFound) || err.Error() != expiredPermissionDetail {
		t.Fatalf("ResolvePermission = %v, want %q", err, expiredPermissionDetail)
	}
	got, err := st.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after resolve: %v", err)
	}
	if got.Status != "expired" {
		t.Fatalf("prompt status = %q, want expired", got.Status)
	}
	if replies := provider.replies(); len(replies) != 0 || provider.opened() != 0 {
		t.Fatalf("provider calls after detached resolve = replies %d opened %d, want 0", len(replies), provider.opened())
	}

	_ = eng.ResolvePermission(ctx, sessionID, permID, agent.PermissionDeny)
	if replies := provider.replies(); len(replies) != 0 || provider.opened() != 0 {
		t.Fatalf("provider calls after a second resolve = replies %d opened %d, want 0", len(replies), provider.opened())
	}
	again, err := st.GetPermissionPrompt(ctx, permID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt after second resolve: %v", err)
	}
	if again.Status != "expired" {
		t.Fatalf("prompt status after a second resolve = %q, want expired", again.Status)
	}
}

func TestResolveLiveWaitingPermissionDeliversAllowOnce(t *testing.T) {
	ctx := context.Background()
	st, _ := openStoredResumeStore(t)
	provider := newStoredPermissionDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	useWorktree := false
	const sessionID = "sess-live-perm"
	sess, err := eng.Create(ctx, CreateRequest{
		SessionID:   sessionID,
		ProjectID:   "proj-stored",
		AgentID:     "agy",
		ModelID:     "m1",
		UseWorktree: &useWorktree,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	req := agent.PermissionRequest{ID: "perm-live", Title: "bash", Prompt: "Run the tests?"}
	if err := eng.HandlePermissionRequest(ctx, sess.ID, req); err != nil {
		t.Fatalf("HandlePermissionRequest: %v", err)
	}
	waiting := waitForStatus(t, eng, sess.ID, agent.StateWaitingPermission)
	if waiting.ID != sess.ID {
		t.Fatalf("waiting session = %q, want %q", waiting.ID, sess.ID)
	}

	if err := eng.ResolvePermission(ctx, sess.ID, req.ID, agent.PermissionAllow); err != nil {
		t.Fatalf("ResolvePermission: %v", err)
	}
	replies := provider.replies()
	if len(replies) != 1 || replies[0].SessionID != sess.ID || replies[0].Reply.PermissionID != req.ID || replies[0].Reply.Decision != agent.PermissionAllow {
		t.Fatalf("RespondPermission = %+v, want one allow for %s", replies, req.ID)
	}
	stored, err := st.GetPermissionPrompt(ctx, req.ID)
	if err != nil {
		t.Fatalf("GetPermissionPrompt: %v", err)
	}
	if stored.Status != string(agent.PermissionAllow) {
		t.Fatalf("prompt status = %q, want allow", stored.Status)
	}

	if err := eng.ResolvePermission(ctx, sess.ID, req.ID, agent.PermissionDeny); err != nil {
		t.Fatalf("second ResolvePermission: %v", err)
	}
	if again := provider.replies(); len(again) != 1 || again[0].Reply.Decision != agent.PermissionAllow {
		t.Fatalf("RespondPermission after a second resolve = %+v, want one allow", again)
	}
}

func TestResolveUnknownSessionWithNoPromptStaysNotFound(t *testing.T) {
	ctx := context.Background()
	st, _ := openStoredResumeStore(t)
	provider := newStoredPermissionDouble()
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})

	err := eng.ResolvePermission(ctx, "missing-session", "perm-missing", agent.PermissionAllow)
	if !errors.Is(err, store.ErrNotFound) || err.Error() != "store: not found" {
		t.Fatalf("ResolvePermission = %v, want store: not found", err)
	}
	if replies := provider.replies(); len(replies) != 0 || provider.opened() != 0 {
		t.Fatalf("provider calls = replies %d opened %d, want 0", len(replies), provider.opened())
	}
}

type recordedPermission struct {
	SessionID string
	Reply     agent.PermissionReply
}

type storedPermissionRun struct {
	events chan agent.AgentEvent
	closed bool
}

type storedPermissionDouble struct {
	mu          sync.Mutex
	repliesSeen []recordedPermission
	starts      int
	resumes     int
	runs        map[string]*storedPermissionRun
}

func newStoredPermissionDouble() *storedPermissionDouble {
	return &storedPermissionDouble{runs: make(map[string]*storedPermissionRun)}
}

func (p *storedPermissionDouble) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.starts++
	run := &storedPermissionRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          run.events,
	}, nil
}

func (p *storedPermissionDouble) SendInput(context.Context, string, agent.Input) error { return nil }

func (p *storedPermissionDouble) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resumes++
	run := &storedPermissionRun{events: make(chan agent.AgentEvent, 4)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *storedPermissionDouble) RespondPermission(_ context.Context, sessionID string, reply agent.PermissionReply) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.repliesSeen = append(p.repliesSeen, recordedPermission{SessionID: sessionID, Reply: reply})
	return nil
}

func (p *storedPermissionDouble) Stop(_ context.Context, sessionID string) error {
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

func (p *storedPermissionDouble) replies() []recordedPermission {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]recordedPermission, len(p.repliesSeen))
	copy(out, p.repliesSeen)
	return out
}

func (p *storedPermissionDouble) opened() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.starts + p.resumes
}
