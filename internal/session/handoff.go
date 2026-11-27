package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

// errNotImplemented marks handoff and permission behavior that is not built yet.
var errNotImplemented = errors.New("session: not implemented")

const handoffBriefMaxBytes = 16 * 1024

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
		return trimUTF8Bytes(header, handoffBriefMaxBytes), nil
	}
	excerpt := cp.DiffPatch
	budget := handoffBriefMaxBytes - len(header)
	if len(excerpt) > budget {
		excerpt = trimUTF8Bytes(excerpt, budget)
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

func trimUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

// Handoff switches a paused_resumable session onto targetAgentID and targetModelID
// and resumes it in the same worktree. The target provider is fed CompileHandoffBrief.
func (e *SessionEngine) Handoff(ctx context.Context, sessionID, targetAgentID, targetModelID, note string) (store.Session, error) {
	return store.Session{}, errNotImplemented
}
