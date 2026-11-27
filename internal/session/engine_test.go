package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

type fakeSession struct {
	req    agent.StartRequest
	events chan agent.AgentEvent
	inputs []agent.Input
	closed bool
}

type fakeProvider struct {
	mu       sync.Mutex
	sessions map[string]*fakeSession
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{
		sessions: make(map[string]*fakeSession),
	}
}

func (p *fakeProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	fs := &fakeSession{
		req:    req,
		events: make(chan agent.AgentEvent, 128),
	}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          fs.events,
	}, nil
}

func (p *fakeProvider) SendInput(_ context.Context, sessionID string, input agent.Input) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	fs, ok := p.sessions[sessionID]
	if !ok {
		return fmt.Errorf("fake provider: unknown session %q", sessionID)
	}
	fs.inputs = append(fs.inputs, input)
	return nil
}

func (p *fakeProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	fs := &fakeSession{
		events: make(chan agent.AgentEvent, 128),
	}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          fs.events,
	}, nil
}

func (p *fakeProvider) RespondPermission(_ context.Context, _ string, _ agent.PermissionReply) error {
	return nil
}

func (p *fakeProvider) Stop(_ context.Context, sessionID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	fs, ok := p.sessions[sessionID]
	if !ok {
		return nil
	}
	if !fs.closed {
		fs.closed = true
		close(fs.events)
	}
	return nil
}

func (p *fakeProvider) emitErr(sessionID string, ev agent.AgentEvent) error {
	p.mu.Lock()
	fs, ok := p.sessions[sessionID]
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("fake provider: session %q not started", sessionID)
	}
	ev.SessionID = sessionID
	fs.events <- ev
	return nil
}

func (p *fakeProvider) emit(t *testing.T, sessionID string, ev agent.AgentEvent) {
	t.Helper()
	if err := p.emitErr(sessionID, ev); err != nil {
		t.Fatal(err)
	}
}

func (p *fakeProvider) closeEvents(sessionID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if fs, ok := p.sessions[sessionID]; ok && !fs.closed {
		fs.closed = true
		close(fs.events)
	}
}

func (p *fakeProvider) recordedInputs(sessionID string) []agent.Input {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok {
		return nil
	}
	out := make([]agent.Input, len(fs.inputs))
	copy(out, fs.inputs)
	return out
}

type appendCall struct {
	count int
	kinds []string
}

type countingStore struct {
	store.Store
	mu    sync.Mutex
	calls []appendCall
}

func (c *countingStore) AppendEvents(ctx context.Context, events []store.Event) ([]store.Event, error) {
	out, err := c.Store.AppendEvents(ctx, events)
	if err == nil && len(events) > 0 {
		kinds := make([]string, len(events))
		for i, ev := range events {
			kinds[i] = ev.Kind
		}
		c.mu.Lock()
		c.calls = append(c.calls, appendCall{count: len(events), kinds: kinds})
		c.mu.Unlock()
	}
	return out, err
}

func (c *countingStore) snapshotCalls() []appendCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]appendCall, len(c.calls))
	copy(out, c.calls)
	return out
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Roam Test",
			"GIT_AUTHOR_EMAIL=test@roam.local",
			"GIT_COMMITTER_NAME=Roam Test",
			"GIT_COMMITTER_EMAIL=test@roam.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# repo\n"), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial commit")
	return dir
}

func openMemoryStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func seedProject(t *testing.T, st store.Store, id, repoPath string) {
	t.Helper()
	err := st.CreateProject(context.Background(), store.Project{
		ID:      id,
		Name:    id,
		Path:    repoPath,
		VCSType: "git",
	})
	if err != nil {
		t.Fatalf("create project %s: %v", id, err)
	}
}

func boolPtr(v bool) *bool { return &v }

func waitForStatusErr(eng *SessionEngine, sessionID string, want agent.SessionState) (store.Session, error) {
	deadline := time.Now().Add(2 * time.Second)
	var last store.Session
	for time.Now().Before(deadline) {
		sess, err := eng.Get(context.Background(), sessionID)
		if err == nil {
			last = sess
			if sess.Status == string(want) {
				return sess, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return store.Session{}, fmt.Errorf("session %s status = %q, want %q", sessionID, last.Status, want)
}

func waitForStatus(t *testing.T, eng *SessionEngine, sessionID string, want agent.SessionState) store.Session {
	t.Helper()
	sess, err := waitForStatusErr(eng, sessionID, want)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func TestSessionEngineConcurrentSessionsAndStateTransitions(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	repoA := initGitRepo(t)
	repoB := initGitRepo(t)
	seedProject(t, st, "proj-a", repoA)
	seedProject(t, st, "proj-b", repoB)

	provider := newFakeProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	type createSpec struct {
		req CreateRequest
	}
	specs := []createSpec{
		{req: CreateRequest{SessionID: "sess-a1", ProjectID: "proj-a", AgentID: "fake", ModelID: "m1", BaseRef: "HEAD", UseWorktree: boolPtr(true)}},
		{req: CreateRequest{SessionID: "sess-a2", ProjectID: "proj-a", AgentID: "fake", ModelID: "m1", BaseRef: "HEAD", UseWorktree: boolPtr(true)}},
		{req: CreateRequest{SessionID: "sess-b1", ProjectID: "proj-b", AgentID: "fake", ModelID: "m1", BaseRef: "HEAD"}}, // default use_worktree=true
	}

	created := make([]store.Session, len(specs))
	errs := make([]error, len(specs))
	var wg sync.WaitGroup
	for i, sp := range specs {
		wg.Add(1)
		go func(idx int, req CreateRequest) {
			defer wg.Done()
			created[idx], errs[idx] = eng.Create(ctx, req)
		}(i, sp.req)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("Create(%s) failed: %v", specs[i].req.SessionID, err)
		}
		if created[i].Status != string(agent.StateRunning) {
			t.Fatalf("session %s initial status = %q, want %q", created[i].ID, created[i].Status, agent.StateRunning)
		}
		if created[i].WorktreePath == "" || created[i].WorktreePath == repoA || created[i].WorktreePath == repoB {
			t.Fatalf("session %s expected isolated worktree path, got %q", created[i].ID, created[i].WorktreePath)
		}
		if _, err := os.Stat(created[i].WorktreePath); err != nil {
			t.Fatalf("session %s worktree dir missing: %v", created[i].ID, err)
		}
	}
	if created[0].WorktreePath == created[1].WorktreePath {
		t.Fatalf("concurrent worktree sessions on same project reused path %q", created[0].WorktreePath)
	}

	// Drive concurrent state transitions across all 3 sessions under -race.
	var runWG sync.WaitGroup
	runErrs := make([]error, 3)
	runWG.Add(3)

	// sess-a1: running -> waiting_permission -> running -> SendInput -> completed (and rejects post-terminal running).
	go func() {
		defer runWG.Done()
		defer provider.closeEvents("sess-a1")

		if err := provider.emitErr("sess-a1", agent.AgentEvent{
			Type:       agent.EventPermission,
			Permission: &agent.PermissionRequest{ID: "perm-1", Title: "Run test"},
		}); err != nil {
			runErrs[0] = err
			return
		}
		if _, err := waitForStatusErr(eng, "sess-a1", agent.StateWaitingPermission); err != nil {
			runErrs[0] = err
			return
		}

		if err := provider.emitErr("sess-a1", agent.AgentEvent{
			Type:   agent.EventStatus,
			Status: &agent.Status{State: agent.StateRunning},
		}); err != nil {
			runErrs[0] = err
			return
		}
		if _, err := waitForStatusErr(eng, "sess-a1", agent.StateRunning); err != nil {
			runErrs[0] = err
			return
		}

		if err := eng.SendInput(ctx, "sess-a1", agent.Input{Text: "continue"}); err != nil {
			runErrs[0] = fmt.Errorf("SendInput(sess-a1) failed: %w", err)
			return
		}

		if err := provider.emitErr("sess-a1", agent.AgentEvent{
			Type:   agent.EventStatus,
			Status: &agent.Status{State: agent.StateCompleted},
		}); err != nil {
			runErrs[0] = err
			return
		}
		if _, err := waitForStatusErr(eng, "sess-a1", agent.StateCompleted); err != nil {
			runErrs[0] = err
			return
		}

		// Invalid post-terminal transition must not overwrite completed state.
		if err := provider.emitErr("sess-a1", agent.AgentEvent{
			Type:   agent.EventStatus,
			Status: &agent.Status{State: agent.StateRunning},
		}); err != nil {
			runErrs[0] = err
			return
		}
	}()

	// sess-a2: running -> Stop -> paused_resumable.
	go func() {
		defer runWG.Done()
		if err := eng.Stop(ctx, "sess-a2"); err != nil {
			runErrs[1] = fmt.Errorf("Stop(sess-a2) failed: %w", err)
			return
		}
		if _, err := waitForStatusErr(eng, "sess-a2", agent.StatePausedResumable); err != nil {
			runErrs[1] = err
			return
		}
	}()

	// sess-b1: running -> error -> failed.
	go func() {
		defer runWG.Done()
		defer provider.closeEvents("sess-b1")

		if err := provider.emitErr("sess-b1", agent.AgentEvent{
			Type:  agent.EventError,
			Error: &agent.AgentError{Kind: agent.ErrorProtocol, Message: "bad frame"},
		}); err != nil {
			runErrs[2] = err
			return
		}
		if _, err := waitForStatusErr(eng, "sess-b1", agent.StateFailed); err != nil {
			runErrs[2] = err
			return
		}
	}()

	runWG.Wait()
	for i, err := range runErrs {
		if err != nil {
			t.Fatalf("concurrent session worker %d failed: %v", i, err)
		}
	}

	// Close engine so all session loops finish draining (including post-terminal StateRunning)
	// before asserting final persisted states.
	if err := eng.Close(ctx); err != nil {
		t.Fatalf("Close() failed: %v", err)
	}

	// Verify final persisted states directly in SQLite.
	wantStates := map[string]agent.SessionState{
		"sess-a1": agent.StateCompleted,
		"sess-a2": agent.StatePausedResumable,
		"sess-b1": agent.StateFailed,
	}
	for id, want := range wantStates {
		got, err := st.GetSession(ctx, id)
		if err != nil {
			t.Fatalf("store.GetSession(%s): %v", id, err)
		}
		if got.Status != string(want) {
			t.Fatalf("persisted status for %s = %q, want %q", id, got.Status, want)
		}
	}

	inputs := provider.recordedInputs("sess-a1")
	if len(inputs) != 1 || inputs[0].Text != "continue" {
		t.Fatalf("recorded inputs for sess-a1 = %+v, want [{Text:continue}]", inputs)
	}
}

func TestSessionEngineNonWorktreeConflictReturnsErrWorkingTreeBusy(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	repoA := initGitRepo(t)
	seedProject(t, st, "proj-a", repoA)

	provider := newFakeProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	sess1, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-direct-1",
		ProjectID:   "proj-a",
		AgentID:     "fake",
		ModelID:     "m1",
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Create(sess-direct-1) failed: %v", err)
	}
	if sess1.Status != string(agent.StateRunning) {
		t.Fatalf("sess-direct-1 status = %q, want %q", sess1.Status, agent.StateRunning)
	}

	_, err = eng.Create(ctx, CreateRequest{
		SessionID:   "sess-direct-2",
		ProjectID:   "proj-a",
		AgentID:     "fake",
		ModelID:     "m1",
		UseWorktree: boolPtr(false),
	})
	if !errors.Is(err, ErrWorkingTreeBusy) {
		t.Fatalf("second non-worktree Create error = %v, want ErrWorkingTreeBusy", err)
	}

	// Stopping the first session releases the WriterLease so a subsequent non-worktree session succeeds.
	if err := eng.Stop(ctx, sess1.ID); err != nil {
		t.Fatalf("Stop(sess-direct-1) failed: %v", err)
	}

	sess3, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-direct-3",
		ProjectID:   "proj-a",
		AgentID:     "fake",
		ModelID:     "m1",
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Create(sess-direct-3) after Stop failed: %v", err)
	}
	if sess3.ID != "sess-direct-3" {
		t.Fatalf("got session ID %q, want sess-direct-3", sess3.ID)
	}
}

func TestSessionEngineRapidChunkBatchingAndImmediateFlush(t *testing.T) {
	ctx := context.Background()
	rawStore := openMemoryStore(t)
	counted := &countingStore{Store: rawStore}
	repoA := initGitRepo(t)
	seedProject(t, counted, "proj-a", repoA)

	provider := newFakeProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         counted,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: 50 * time.Millisecond,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	sess, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-stream",
		ProjectID:   "proj-a",
		AgentID:     "fake",
		ModelID:     "m1",
		BaseRef:     "HEAD",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create(sess-stream) failed: %v", err)
	}

	fastSub, unsubFast, err := eng.Subscribe(sess.ID)
	if err != nil {
		t.Fatalf("Subscribe(fast) failed: %v", err)
	}
	defer unsubFast()

	// Stalled subscriber never drains its channel; must not block engine or fastSub.
	_, unsubSlow, err := eng.Subscribe(sess.ID)
	if err != nil {
		t.Fatalf("Subscribe(slow) failed: %v", err)
	}
	defer unsubSlow()

	const chunkCount = 40
	for i := 0; i < chunkCount; i++ {
		provider.emit(t, sess.ID, agent.AgentEvent{
			Type:  agent.EventChunk,
			Chunk: &agent.Chunk{Stream: "assistant", Text: fmt.Sprintf("chunk-%02d", i)},
		})
	}

	// Live subscriber must receive all chunks immediately in order despite the stalled slow subscriber.
	received := make([]LiveEvent, 0, chunkCount)
	receiveDeadline := time.After(500 * time.Millisecond)
	for len(received) < chunkCount {
		select {
		case ev := <-fastSub:
			if ev.Kind == string(agent.EventChunk) {
				received = append(received, ev)
			}
		case <-receiveDeadline:
			t.Fatalf("fast subscriber received %d/%d chunks before timeout", len(received), chunkCount)
		}
	}
	for i, ev := range received {
		if ev.Event.Chunk == nil || ev.Event.Chunk.Text != fmt.Sprintf("chunk-%02d", i) {
			t.Fatalf("live chunk[%d] = %+v, want chunk-%02d", i, ev.Event.Chunk, i)
		}
		if i > 0 && ev.Seq <= received[i-1].Seq {
			t.Fatalf("live seq not strictly increasing at %d: %d <= %d", i, ev.Seq, received[i-1].Seq)
		}
	}

	// Wait for the 50ms flush window to persist all chunks to SQLite.
	var persistedChunks []store.Event
	flushDeadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(flushDeadline) {
		evs, err := rawStore.ListEventsAfter(ctx, sess.ID, 0, 200)
		if err != nil {
			t.Fatalf("ListEventsAfter: %v", err)
		}
		persistedChunks = nil
		for _, ev := range evs {
			if ev.Kind == string(agent.EventChunk) {
				persistedChunks = append(persistedChunks, ev)
			}
		}
		if len(persistedChunks) == chunkCount {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(persistedChunks) != chunkCount {
		t.Fatalf("persisted chunk count = %d, want %d", len(persistedChunks), chunkCount)
	}

	// Verify SQLite writes were batched rather than 1 transaction per chunk.
	callsAfterChunks := counted.snapshotCalls()
	chunkAppendCalls := 0
	for _, c := range callsAfterChunks {
		for _, k := range c.kinds {
			if k == string(agent.EventChunk) {
				chunkAppendCalls++
				break
			}
		}
	}
	if chunkAppendCalls == 0 || chunkAppendCalls >= chunkCount/4 {
		t.Fatalf("expected batched chunk writes (1..%d AppendEvents calls for %d chunks), got %d", chunkCount/4-1, chunkCount, chunkAppendCalls)
	}

	// Emit a buffered chunk immediately followed by block, permission, and status events;
	// all must flush immediately in exact order without waiting for another 50ms tick.
	provider.emit(t, sess.ID, agent.AgentEvent{
		Type:  agent.EventChunk,
		Chunk: &agent.Chunk{Stream: "assistant", Text: "tail-chunk"},
	})
	provider.emit(t, sess.ID, agent.AgentEvent{
		Type:  agent.EventBlock,
		Block: &agent.Block{Kind: "markdown", Content: "summary"},
	})
	provider.emit(t, sess.ID, agent.AgentEvent{
		Type:       agent.EventPermission,
		Permission: &agent.PermissionRequest{ID: "perm-stream", Title: "Approve"},
	})
	provider.emit(t, sess.ID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StateRunning},
	})
	provider.emit(t, sess.ID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StateCompleted},
	})
	provider.closeEvents(sess.ID)

	waitForStatus(t, eng, sess.ID, agent.StateCompleted)

	allEvents, err := rawStore.ListEventsAfter(ctx, sess.ID, 0, 200)
	if err != nil {
		t.Fatalf("ListEventsAfter(final): %v", err)
	}
	// Verify ordering of every persisted event and that chunk payloads match 0..39 + tail-chunk.
	var prevSeq int64
	chunkIdx := 0
	var sawBlock, sawPermission, sawStatus bool
	for _, ev := range allEvents {
		if ev.Seq <= prevSeq {
			t.Fatalf("persisted event seq not strictly increasing: %d <= %d (kind=%s)", ev.Seq, prevSeq, ev.Kind)
		}
		prevSeq = ev.Seq
		switch ev.Kind {
		case string(agent.EventChunk):
			var c agent.Chunk
			if err := json.Unmarshal([]byte(ev.PayloadJSON), &c); err != nil {
				t.Fatalf("unmarshal chunk payload %q: %v", ev.PayloadJSON, err)
			}
			wantText := fmt.Sprintf("chunk-%02d", chunkIdx)
			if chunkIdx == chunkCount {
				wantText = "tail-chunk"
			}
			if c.Text != wantText {
				t.Fatalf("persisted chunk[%d] text = %q, want %q", chunkIdx, c.Text, wantText)
			}
			chunkIdx++
		case string(agent.EventBlock):
			if chunkIdx != chunkCount+1 {
				t.Fatalf("block persisted out of order before all chunks (chunkIdx=%d)", chunkIdx)
			}
			sawBlock = true
		case string(agent.EventPermission):
			if !sawBlock {
				t.Fatalf("permission persisted before block")
			}
			sawPermission = true
		case string(agent.EventStatus):
			sawStatus = true
		}
	}
	if chunkIdx != chunkCount+1 || !sawBlock || !sawPermission || !sawStatus {
		t.Fatalf("missing expected persisted events: chunks=%d/%d block=%v perm=%v status=%v",
			chunkIdx, chunkCount+1, sawBlock, sawPermission, sawStatus)
	}

	// Verify EventBatcher buffers chunks under a long flush interval and flushes
	// immediately in exact sequence order (including any preceding buffered chunk)
	// for all four non-chunk kinds: block, permission, status, and checkpoint.
	batcher := NewEventBatcher(rawStore, 5*time.Second)
	defer func() { _ = batcher.Close(context.Background()) }()

	immediateCases := []struct {
		name    string
		kind    string
		payload string
	}{
		{name: "block", kind: string(agent.EventBlock), payload: `{"kind":"markdown","content":"immediate-block"}`},
		{name: "permission", kind: string(agent.EventPermission), payload: `{"id":"perm-imm","title":"Approve"}`},
		{name: "status", kind: string(agent.EventStatus), payload: `{"state":"running"}`},
		{name: "checkpoint", kind: EventKindCheckpoint, payload: `{"checkpoint_id":"cp-1"}`},
	}

	nextSeq := prevSeq + 1
	lastEventID := allEvents[len(allEvents)-1].ID
	for _, tc := range immediateCases {
		chunkSeq := nextSeq
		nextSeq++
		if err := batcher.Enqueue(ctx, store.Event{
			SessionID:   sess.ID,
			Seq:         chunkSeq,
			Kind:        string(agent.EventChunk),
			PayloadJSON: fmt.Sprintf(`{"stream":"assistant","text":"pre-%s"}`, tc.name),
		}); err != nil {
			t.Fatalf("EventBatcher.Enqueue(chunk before %s): %v", tc.name, err)
		}

		pending, err := rawStore.ListEventsAfter(ctx, sess.ID, lastEventID, 10)
		if err != nil {
			t.Fatalf("ListEventsAfter(buffered chunk before %s): %v", tc.name, err)
		}
		if len(pending) != 0 {
			t.Fatalf("chunk before %s flushed prematurely before 5s interval: got %+v", tc.name, pending)
		}

		immediateSeq := nextSeq
		nextSeq++
		if err := batcher.Enqueue(ctx, store.Event{
			SessionID:   sess.ID,
			Seq:         immediateSeq,
			Kind:        tc.kind,
			PayloadJSON: tc.payload,
		}); err != nil {
			t.Fatalf("EventBatcher.Enqueue(%s): %v", tc.name, err)
		}

		flushed, err := rawStore.ListEventsAfter(ctx, sess.ID, lastEventID, 10)
		if err != nil {
			t.Fatalf("ListEventsAfter(%s): %v", tc.name, err)
		}
		if len(flushed) != 2 ||
			flushed[0].Kind != string(agent.EventChunk) || flushed[0].Seq != chunkSeq ||
			flushed[1].Kind != tc.kind || flushed[1].Seq != immediateSeq {
			t.Fatalf("%s did not flush preceding chunk + %s immediately in order: got %+v", tc.name, tc.kind, flushed)
		}
		lastEventID = flushed[len(flushed)-1].ID
	}
}
