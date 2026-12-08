package session

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
)

const (
	storedInputBrief = "STORED_INPUT_CHECKPOINT_BRIEF"
	storedInputText  = "deliver this stored text once"
)

func TestSendInputToStoredACPRowOnFreshEngineWhenProviderDoubleResumes(t *testing.T) {
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredInputDouble(nil)
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	const sessionID = "sess-acp-stored"
	const nativeID = "native-acp-stored"
	insertStoredSession(t, st, storedSessionRow{
		ID: sessionID, ProjectID: "proj-stored", AgentID: "agy", ModelID: "m1",
		Worktree: project, Status: string(agent.StatePausedResumable), NativeID: nativeID,
		Summary: storedInputBrief,
	})
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Subscribe before SendInput = %v, want no map entry on the fresh engine", err)
	}

	if err := eng.SendInput(ctx, sessionID, agent.Input{Text: storedInputText}); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	resumes := provider.resumeCalls()
	if len(resumes) != 1 || resumes[0].SessionID != sessionID || resumes[0].NativeSessionID != nativeID {
		t.Fatalf("provider Resume calls = %+v, want one reopen of %s", resumes, nativeID)
	}
	if starts := provider.startCalls(); len(starts) != 0 {
		t.Fatalf("StartSession calls = %+v, want 0 when the provider double reopens the native session", starts)
	}
	if got := acpTextDeliveries(provider, storedInputText); got != 1 {
		t.Fatalf("provider saw %q %d times, want 1; calls %+v", storedInputText, got, provider.allCalls())
	}
	if prompt := provider.promptText(); strings.Contains(prompt, storedInputBrief) {
		t.Fatalf("checkpoint brief was pasted into the reopen: %q", prompt)
	}
	got, err := eng.Get(ctx, sessionID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != string(agent.StateRunning) || got.NativeSessionID != nativeID {
		t.Fatalf("stored session = status %q native %q, want running %s", got.Status, got.NativeSessionID, nativeID)
	}
}

func TestSendInputToStoredRowStartsOnceWhenProviderDoubleReturnsCapabilityUnsupportedBecauseRealPTYCannotResume(t *testing.T) {
	ctx := context.Background()
	st, project := openStoredResumeStore(t)
	provider := newStoredInputDouble(&agent.AgentError{
		Kind:    agent.ErrorKind("CAPABILITY_UNSUPPORTED"),
		Message: "session resume is not supported",
	})
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	const sessionID = "sess-pty-stored"
	const nativeID = "native-pty-stored"
	insertStoredSession(t, st, storedSessionRow{
		ID: sessionID, ProjectID: "proj-stored", AgentID: "agy", ModelID: "m1",
		Worktree: project, Status: string(agent.StatePausedResumable), NativeID: nativeID,
		Summary: storedInputBrief,
	})
	if _, _, err := eng.Subscribe(sessionID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Subscribe before SendInput = %v, want no map entry on the fresh engine", err)
	}

	if err := eng.SendInput(ctx, sessionID, agent.Input{Text: storedInputText}); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	resumes := provider.resumeCalls()
	if len(resumes) != 1 || resumes[0].NativeSessionID != nativeID {
		t.Fatalf("provider Resume calls = %+v, want one call with %s before the fresh start", resumes, nativeID)
	}
	starts := provider.startCalls()
	if len(starts) != 1 {
		t.Fatalf("StartSession calls = %d, want 1", len(starts))
	}
	prompt := starts[0].InitialPrompt
	if !strings.Contains(prompt, storedInputBrief) || !strings.Contains(prompt, storedInputText) {
		t.Fatalf("StartSession prompt = %q, want the checkpoint brief and the text", prompt)
	}
	for _, in := range provider.inputCalls() {
		if strings.Contains(in.Text, storedInputText) {
			t.Fatalf("SendInput was called with the same text: text=%q", in.Text)
		}
	}
	got, err := eng.Get(ctx, sessionID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != string(agent.StateRunning) {
		t.Fatalf("stored session status = %q, want %q", got.Status, agent.StateRunning)
	}
}

func TestSendInputOnLiveRunningOrWaitingPermissionDoesNotResume(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		assertLiveSendDoesNotResume(t, false, "ping the live session")
	})
	t.Run("waiting_permission", func(t *testing.T) {
		assertLiveSendDoesNotResume(t, true, "ping the waiting session")
	})
}

func assertLiveSendDoesNotResume(t *testing.T, waiting bool, text string) {
	t.Helper()
	ctx := context.Background()
	st, _ := openStoredResumeStore(t)
	provider := newStoredInputDouble(nil)
	eng := newStoredResumeEngine(t, st, map[string]agent.AgentProvider{"agy": provider})
	sessionID := "sess-live-running"
	if waiting {
		sessionID = "sess-live-waiting"
	}
	useWorktree := false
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
	if _, unsub, err := eng.Subscribe(sess.ID); err != nil {
		t.Fatalf("Subscribe live session: %v", err)
	} else {
		unsub()
	}
	if waiting {
		provider.emit(t, sess.ID, agent.AgentEvent{
			Type:       agent.EventPermission,
			Permission: &agent.PermissionRequest{ID: "perm-live", Title: "Run test"},
		})
		waitForStatus(t, eng, sess.ID, agent.StateWaitingPermission)
	} else if sess.Status != string(agent.StateRunning) {
		t.Fatalf("status after Create = %q, want %q", sess.Status, agent.StateRunning)
	}

	beforeStarts := len(provider.startCalls())
	if err := eng.SendInput(ctx, sess.ID, agent.Input{Text: text}); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	if got := provider.resumeCalls(); len(got) != 0 {
		t.Fatalf("live send resumed: %+v", got)
	}
	if got := len(provider.startCalls()); got != beforeStarts {
		t.Fatalf("live send started %d session(s), want 0", got-beforeStarts)
	}
	inputs := provider.inputCalls()
	if len(inputs) != 1 || inputs[0].Text != text || inputs[0].Audio != nil {
		t.Fatalf("provider SendInput = %s, want one text %q", describeStoredInputs(inputs), text)
	}
}

func acpTextDeliveries(p *storedInputDouble, text string) int {
	n := 0
	for _, call := range p.resumeCalls() {
		if strings.Contains(call.OverridePrompt, text) {
			n++
		}
	}
	for _, in := range p.inputCalls() {
		if strings.Contains(in.Text, text) {
			n++
		}
	}
	return n
}

type storedInputCall struct {
	op     string
	start  agent.StartRequest
	resume agent.ResumeRequest
	input  agent.Input
}

type storedInputRun struct {
	events chan agent.AgentEvent
	closed bool
}

type storedInputDouble struct {
	mu        sync.Mutex
	calls     []storedInputCall
	runs      map[string]*storedInputRun
	resumeErr error
}

func newStoredInputDouble(resumeErr error) *storedInputDouble {
	return &storedInputDouble{
		runs:      make(map[string]*storedInputRun),
		resumeErr: resumeErr,
	}
}

func (p *storedInputDouble) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputCall{op: "start", start: req})
	run := &storedInputRun{events: make(chan agent.AgentEvent, 8)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-fresh-" + req.SessionID,
		Events:          run.events,
	}, nil
}

func (p *storedInputDouble) SendInput(_ context.Context, sessionID string, input agent.Input) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputCall{op: "input", input: copyStoredInput(input), start: agent.StartRequest{SessionID: sessionID}})
	return nil
}

func (p *storedInputDouble) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, storedInputCall{op: "resume", resume: req})
	if p.resumeErr != nil {
		return nil, p.resumeErr
	}
	run := &storedInputRun{events: make(chan agent.AgentEvent, 8)}
	p.runs[req.SessionID] = run
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          run.events,
	}, nil
}

func (p *storedInputDouble) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *storedInputDouble) Stop(_ context.Context, sessionID string) error {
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

func (p *storedInputDouble) emit(t *testing.T, sessionID string, ev agent.AgentEvent) {
	t.Helper()
	p.mu.Lock()
	run := p.runs[sessionID]
	p.mu.Unlock()
	if run == nil {
		t.Fatalf("provider has no session %s", sessionID)
	}
	ev.SessionID = sessionID
	run.events <- ev
}

func (p *storedInputDouble) allCalls() []storedInputCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]storedInputCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *storedInputDouble) startCalls() []agent.StartRequest {
	var out []agent.StartRequest
	for _, call := range p.allCalls() {
		if call.op == "start" {
			out = append(out, call.start)
		}
	}
	return out
}

func (p *storedInputDouble) resumeCalls() []agent.ResumeRequest {
	var out []agent.ResumeRequest
	for _, call := range p.allCalls() {
		if call.op == "resume" {
			out = append(out, call.resume)
		}
	}
	return out
}

func (p *storedInputDouble) inputCalls() []agent.Input {
	var out []agent.Input
	for _, call := range p.allCalls() {
		if call.op == "input" {
			out = append(out, call.input)
		}
	}
	return out
}

func (p *storedInputDouble) promptText() string {
	var b strings.Builder
	for _, call := range p.allCalls() {
		b.WriteString(call.start.InitialPrompt)
		b.WriteString(call.resume.OverridePrompt)
		b.WriteString(call.input.Text)
	}
	return b.String()
}

func copyStoredInput(input agent.Input) agent.Input {
	if input.Audio == nil {
		return input
	}
	cp := *input.Audio
	cp.Data = append([]byte(nil), input.Audio.Data...)
	input.Audio = &cp
	return input
}

func describeStoredInputs(inputs []agent.Input) string {
	parts := make([]string, 0, len(inputs))
	for _, in := range inputs {
		audio := "none"
		if in.Audio != nil {
			audio = in.Audio.Format
		}
		parts = append(parts, "text="+in.Text+" audio="+audio)
	}
	return strings.Join(parts, "; ")
}
