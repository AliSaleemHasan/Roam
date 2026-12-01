package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func TestSessionEngineSetProvidersReloadsWithoutInterruptingActiveSessions(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)
	seedProject(t, st, "proj-alpha", initGitRepo(t))
	seedProject(t, st, "proj-beta", initGitRepo(t))

	alphaProv := newFakeProvider()
	betaProv := newFakeProvider()

	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"alpha": alphaProv},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	// Start an active session on alpha.
	alphaSess, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-alpha",
		ProjectID:   "proj-alpha",
		AgentID:     "alpha",
		ModelID:     "m1",
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Create(alpha) failed: %v", err)
	}

	subCh, unsub, err := eng.Subscribe(alphaSess.ID)
	if err != nil {
		t.Fatalf("Subscribe(alpha) failed: %v", err)
	}
	defer unsub()

	// Beta is not registered yet.
	if _, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-beta-before",
		ProjectID:   "proj-beta",
		AgentID:     "beta",
		ModelID:     "m2",
		UseWorktree: boolPtr(false),
	}); !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("Create(beta) before SetProviders err = %v, want %v", err, ErrProviderNotFound)
	}

	// Replace providers so beta is registered (and alpha is no longer in the provider map).
	eng.SetProviders(map[string]agent.AgentProvider{
		"beta": betaProv,
	})

	// Existing active session on alpha must remain alive and responsive.
	if err := eng.SendInput(ctx, alphaSess.ID, agent.Input{Text: "still alive"}); err != nil {
		t.Fatalf("SendInput(alpha) after SetProviders failed: %v", err)
	}
	gotInputs := alphaProv.recordedInputs(alphaSess.ID)
	if len(gotInputs) != 1 || gotInputs[0].Text != "still alive" {
		t.Fatalf("alpha recorded inputs = %+v, want [still alive]", gotInputs)
	}

	alphaProv.emit(t, alphaSess.ID, agent.AgentEvent{
		Type:  agent.EventChunk,
		Chunk: &agent.Chunk{Stream: "assistant", Text: "pong"},
	})
	select {
	case ev := <-subCh:
		if ev.Event.Chunk == nil || ev.Event.Chunk.Text != "pong" {
			t.Fatalf("alpha live event chunk = %+v, want pong", ev.Event.Chunk)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for live event from active alpha session")
	}

	// Newly added beta provider must be immediately usable for Create.
	betaSess, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-beta",
		ProjectID:   "proj-beta",
		AgentID:     "beta",
		ModelID:     "m2",
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Create(beta) after SetProviders failed: %v", err)
	}
	if betaSess.AgentID != "beta" || betaSess.Status != string(agent.StateRunning) {
		t.Fatalf("beta session = %+v, want agent beta status running", betaSess)
	}

	// Active alpha session can still stop cleanly.
	if err := eng.Stop(ctx, alphaSess.ID); err != nil {
		t.Fatalf("Stop(alpha) failed: %v", err)
	}
	waitForStatus(t, eng, alphaSess.ID, agent.StatePausedResumable)
}

func TestSessionEngineSetProvidersClonesMapAndIsRaceFree(t *testing.T) {
	ctx := context.Background()
	st := openMemoryStore(t)

	prov1 := newFakeProvider()
	prov2 := newFakeProvider()

	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Leases:        vcs.NewWriterLease(),
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })

	// Mutating the caller's map after SetProviders must not affect the engine.
	callerMap := map[string]agent.AgentProvider{
		"p1": prov1,
	}
	eng.SetProviders(callerMap)
	delete(callerMap, "p1")
	callerMap["p2"] = prov2

	seedProject(t, st, "proj-clone-1", t.TempDir())
	seedProject(t, st, "proj-clone-2", t.TempDir())

	if _, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-clone-1",
		ProjectID:   "proj-clone-1",
		AgentID:     "p1",
		ModelID:     "m1",
		UseWorktree: boolPtr(false),
	}); err != nil {
		t.Fatalf("Create(p1) after caller map mutation failed: %v", err)
	}
	if _, err := eng.Create(ctx, CreateRequest{
		SessionID:   "sess-clone-2",
		ProjectID:   "proj-clone-2",
		AgentID:     "p2",
		ModelID:     "m2",
		UseWorktree: boolPtr(false),
	}); !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("Create(p2) after caller map mutation err = %v, want %v", err, ErrProviderNotFound)
	}

	// Concurrent SetProviders and Create must be race-free under -race.
	const (
		creators   = 6
		updaters   = 4
		iterations = 20
	)
	for i := 0; i < creators; i++ {
		for j := 0; j < iterations; j++ {
			seedProject(t, st, fmt.Sprintf("proj-race-%d-%d", i, j), t.TempDir())
		}
	}

	errCh := make(chan error, creators+updaters)
	var wg sync.WaitGroup

	for i := 0; i < updaters; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				if (id+j)%2 == 0 {
					eng.SetProviders(map[string]agent.AgentProvider{"p1": prov1})
				} else {
					eng.SetProviders(map[string]agent.AgentProvider{"p1": prov1, "p2": prov2})
				}
			}
		}(i)
	}

	for i := 0; i < creators; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				agentID := "p1"
				if j%2 == 1 {
					agentID = "p2"
				}
				_, err := eng.Create(ctx, CreateRequest{
					ProjectID:   fmt.Sprintf("proj-race-%d-%d", id, j),
					AgentID:     agentID,
					ModelID:     "m1",
					UseWorktree: boolPtr(false),
				})
				if err != nil && !errors.Is(err, ErrProviderNotFound) {
					errCh <- fmt.Errorf("Create(%s) unexpected err: %w", agentID, err)
					return
				}
			}
		}(i)
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
