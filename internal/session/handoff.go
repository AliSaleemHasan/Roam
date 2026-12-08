package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	handoffBriefMaxBytes = 16 * 1024
	handoffNoteMaxBytes  = 1024
	maxCompletedSteps    = 500
)

// CompileHandoffBrief builds the bounded prompt handed to a replacement model.
// The brief includes the goal, completed steps, and checkpoint fields, and it
// excerpts a checkpoint diff instead of copying it whole.
func CompileHandoffBrief(cp store.Checkpoint, goal string, recentSteps []string) (string, error) {
	changed := changedPathsFromDiff(cp.DiffPatch)
	untracked, err := untrackedPaths(cp.UntrackedManifestJSON)
	if err != nil {
		return "", err
	}

	reason := cp.FailureReason
	if reason == "" {
		reason = cp.SummaryBrief
	}

	var b strings.Builder
	b.WriteString("Goal:\n")
	b.WriteString(goal)
	b.WriteString("\n\nCompleted steps:\n")
	if len(recentSteps) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, step := range recentSteps {
			b.WriteString("- ")
			b.WriteString(step)
			b.WriteByte('\n')
		}
	}
	b.WriteString("\nFailure reason:\n")
	b.WriteString(reason)
	b.WriteString("\n\ngit_head_sha: ")
	b.WriteString(cp.GitHeadSHA)
	b.WriteString("\n\nChanged files:\n")
	writeBriefPaths(&b, changed)
	b.WriteString("\nUntracked files:\n")
	writeBriefPaths(&b, untracked)
	b.WriteString("\nDiff excerpt:\n")

	header := b.String()
	if len(header) >= handoffBriefMaxBytes {
		return store.TrimUTF8Prefix(header, handoffBriefMaxBytes), nil
	}
	excerpt := cp.DiffPatch
	budget := handoffBriefMaxBytes - len(header)
	if len(excerpt) > budget {
		excerpt = store.TrimUTF8Prefix(excerpt, budget)
	}
	return header + excerpt, nil
}

func writeBriefPaths(b *strings.Builder, paths []string) {
	if len(paths) == 0 {
		b.WriteString("(none)\n")
		return
	}
	for _, path := range paths {
		b.WriteString("- ")
		b.WriteString(path)
		b.WriteByte('\n')
	}
}

func changedPathsFromDiff(diff string) []string {
	if diff == "" {
		return nil
	}
	var paths []string
	seen := make(map[string]struct{})
	for _, line := range strings.Split(diff, "\n") {
		const prefix = "diff --git a/"
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		rest := strings.TrimPrefix(line, prefix)
		path, _, _ := strings.Cut(rest, " b/")
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	return paths
}

func untrackedPaths(manifest string) ([]string, error) {
	if strings.TrimSpace(manifest) == "" {
		return nil, nil
	}
	var files []vcs.UntrackedFile
	if err := json.Unmarshal([]byte(manifest), &files); err != nil {
		return nil, fmt.Errorf("session: decode untracked manifest: %w", err)
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file.Path == "" {
			continue
		}
		paths = append(paths, file.Path)
	}
	return paths, nil
}

func briefWithNote(brief, note string) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return brief
	}
	prefix := store.TrimUTF8Prefix("Note:\n"+note+"\n\n", handoffNoteMaxBytes)
	if len(prefix)+len(brief) <= handoffBriefMaxBytes {
		return prefix + brief
	}
	keep := handoffBriefMaxBytes - len(prefix)
	if keep <= 0 {
		return prefix
	}
	return prefix + store.TrimUTF8Prefix(brief, keep)
}

// Handoff switches a paused session onto targetAgentID and targetModelID and starts
// the target in the same work directory. A stored row the map does not hold is attached
// as paused_resumable first. The target is fed CompileHandoffBrief and does not load
// the previous native session.
func (e *SessionEngine) Handoff(ctx context.Context, sessionID, targetAgentID, targetModelID, note string) (store.Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.cfg.Store == nil {
		return store.Session{}, errors.New("session: store is required")
	}
	provider, ok := e.providerFor(targetAgentID)
	if !ok || provider == nil {
		return store.Session{}, fmt.Errorf("%w: %s", ErrProviderNotFound, targetAgentID)
	}
	ctx, release, err := e.beginSessionOp(ctx, sessionID)
	if err != nil {
		return store.Session{}, err
	}
	defer release()

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return store.Session{}, errEngineClosed
	}
	ms, live := e.sessions[sessionID]
	e.mu.Unlock()
	if live {
		if err := requirePausedHandoff(ms); err != nil {
			return store.Session{}, err
		}
	}

	sess, err := e.Get(ctx, sessionID)
	if err != nil {
		return store.Session{}, err
	}

	attached := false
	keepAttached := false
	defer func() {
		if !attached || keepAttached {
			return
		}
		e.mu.Lock()
		if e.sessions[sessionID] == ms {
			delete(e.sessions, sessionID)
		}
		e.mu.Unlock()
	}()

	if !live {
		ms, err = e.attachStoredSession(ctx, sess)
		if err != nil {
			return store.Session{}, err
		}
		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			return store.Session{}, errEngineClosed
		}
		if existing, ok := e.sessions[sessionID]; ok {
			ms = existing
			e.mu.Unlock()
			if err := requirePausedHandoff(ms); err != nil {
				return store.Session{}, err
			}
		} else {
			e.sessions[sessionID] = ms
			attached = true
			e.mu.Unlock()
		}
	} else if sess.Status != string(agent.StatePausedResumable) {
		return store.Session{}, ErrInvalidTransition
	}

	if err := e.finishLiveRun(ctx, ms); err != nil {
		return store.Session{}, err
	}
	if err := requirePausedHandoff(ms); err != nil {
		return store.Session{}, err
	}

	cp, cpErr := e.cfg.Store.LatestCheckpoint(ctx, sessionID)
	if cpErr != nil && !errors.Is(cpErr, store.ErrNotFound) {
		return store.Session{}, cpErr
	}
	if cpErr != nil {
		cp = store.Checkpoint{}
	}

	steps, err := completedSteps(ctx, e.cfg.Store, sessionID)
	if err != nil {
		return store.Session{}, err
	}
	brief, err := CompileHandoffBrief(cp, ms.initialPrompt, steps)
	if err != nil {
		return store.Session{}, err
	}
	brief = briefWithNote(brief, note)

	if err := e.cfg.Store.UpdateSessionAgent(ctx, sessionID, targetAgentID, targetModelID, ""); err != nil {
		return store.Session{}, err
	}
	ms.mu.Lock()
	prevProvider := ms.provider
	oldHandle := ms.handle
	prevNative := ""
	if oldHandle != nil {
		prevNative = oldHandle.NativeSessionID
		oldHandle.NativeSessionID = ""
	}
	ms.provider = provider
	ms.mu.Unlock()

	switched, resumeErr := e.resume(ctx, sessionID, brief, true)
	ms.mu.Lock()
	replaced := ms.handle != oldHandle
	nativeID := ""
	if ms.handle != nil {
		nativeID = ms.handle.NativeSessionID
	}
	ms.mu.Unlock()
	keepAttached = resumeErr == nil || replaced

	restoreCtx := context.WithoutCancel(ctx)
	if resumeErr != nil && !replaced {
		rbErr := e.cfg.Store.UpdateSessionAgent(restoreCtx, sessionID, sess.AgentID, sess.ModelID, sess.NativeSessionID)
		ms.mu.Lock()
		if ms.handle == oldHandle {
			ms.provider = prevProvider
			if ms.handle != nil {
				ms.handle.NativeSessionID = prevNative
			}
		}
		ms.mu.Unlock()
		if rbErr != nil {
			return store.Session{}, errors.Join(resumeErr, rbErr)
		}
		return store.Session{}, resumeErr
	}
	if nativeID != "" && (resumeErr != nil || nativeID != switched.NativeSessionID) {
		if upErr := e.cfg.Store.UpdateSessionAgent(restoreCtx, sessionID, targetAgentID, targetModelID, nativeID); upErr != nil {
			if resumeErr != nil {
				return store.Session{}, errors.Join(resumeErr, upErr)
			}
			return store.Session{}, upErr
		}
		if resumeErr != nil {
			return store.Session{}, resumeErr
		}
		return e.Get(ctx, sessionID)
	}
	if resumeErr != nil {
		return store.Session{}, resumeErr
	}
	return switched, nil
}

func requirePausedHandoff(ms *managedSession) error {
	if ms.getState() != agent.StatePausedResumable {
		return ErrInvalidTransition
	}
	return nil
}

func completedSteps(ctx context.Context, st store.Store, sessionID string) ([]string, error) {
	events, err := st.ListEventsAfter(ctx, sessionID, 0, maxCompletedSteps)
	if err != nil {
		return nil, err
	}
	steps := make([]string, 0)
	for _, ev := range events {
		if ev.Kind != string(agent.EventBlock) {
			continue
		}
		var block agent.Block
		if err := json.Unmarshal([]byte(ev.PayloadJSON), &block); err != nil {
			continue
		}
		if strings.TrimSpace(block.Content) == "" {
			continue
		}
		steps = append(steps, block.Content)
	}
	return steps, nil
}
