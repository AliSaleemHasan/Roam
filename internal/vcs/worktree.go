package vcs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type WorktreeManager struct {
	baseDir string
	git     *GitDriver
}

func NewWorktreeManager(baseDir string) *WorktreeManager {
	return &WorktreeManager{
		baseDir: strings.TrimSpace(baseDir),
		git:     NewGitDriver(),
	}
}

func (m *WorktreeManager) Create(ctx context.Context, repoPath, sessionID, baseRef string) (string, error) {
	if err := validateRepoDir(repoPath); err != nil {
		return "", err
	}
	if err := validateSessionID(sessionID); err != nil {
		return "", err
	}
	if err := validateRef("baseRef", baseRef); err != nil {
		return "", err
	}

	baseDir, err := m.resolveBaseDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", fmt.Errorf("vcs: create worktree base dir: %w", err)
	}

	wtPath, err := worktreePathForSession(baseDir, sessionID)
	if err != nil {
		return "", err
	}

	if _, _, err := m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxStderrBytes, "worktree", "add", "--detach", wtPath, baseRef); err != nil {
		return "", err
	}
	return wtPath, nil
}

func (m *WorktreeManager) Remove(ctx context.Context, repoPath, sessionID string) error {
	if err := validateRepoDir(repoPath); err != nil {
		return err
	}
	if err := validateSessionID(sessionID); err != nil {
		return err
	}

	baseDir, err := m.resolveBaseDir()
	if err != nil {
		return err
	}
	wtPath, err := worktreePathForSession(baseDir, sessionID)
	if err != nil {
		return err
	}

	_, _, removeErr := m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxStderrBytes, "worktree", "remove", "--force", wtPath)
	if removeErr == nil {
		return nil
	}
	if _, statErr := os.Stat(wtPath); errors.Is(statErr, os.ErrNotExist) {
		_, _, pruneErr := m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxStderrBytes, "worktree", "prune")
		return pruneErr
	}
	return removeErr
}

func (m *WorktreeManager) PruneStale(ctx context.Context, repoPath string, activeSessionIDs []string) error {
	if err := validateRepoDir(repoPath); err != nil {
		return err
	}

	baseDir, err := m.resolveBaseDir()
	if err != nil {
		return err
	}
	canonicalBase, err := canonicalizePath(baseDir)
	if err != nil {
		return err
	}

	active := make(map[string]struct{}, len(activeSessionIDs))
	for _, id := range activeSessionIDs {
		active[id] = struct{}{}
	}

	out, _, err := m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxMetadataBytes, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}

	for _, wtPath := range parseWorktreeList(out) {
		canonicalWT, err := canonicalizePath(wtPath)
		if err != nil {
			continue
		}
		if filepath.Dir(canonicalWT) != canonicalBase {
			continue
		}
		sessionID := filepath.Base(canonicalWT)
		if _, keep := active[sessionID]; keep {
			continue
		}
		if _, statErr := os.Stat(wtPath); statErr == nil {
			if _, _, err := m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxStderrBytes, "worktree", "remove", "--force", wtPath); err != nil {
				return err
			}
		}
	}

	_, _, err = m.git.runBounded(ctx, repoPath, m.git.localTimeout, maxStderrBytes, "worktree", "prune")
	return err
}

func (m *WorktreeManager) resolveBaseDir() (string, error) {
	if m.baseDir != "" {
		return filepath.Clean(m.baseDir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("vcs: resolve home directory: %w", err)
	}
	return filepath.Join(home, ".roam", "worktrees"), nil
}

func worktreePathForSession(baseDir, sessionID string) (string, error) {
	cleanBase := filepath.Clean(baseDir)
	wtPath := filepath.Join(cleanBase, sessionID)
	if filepath.Dir(wtPath) != cleanBase {
		return "", fmt.Errorf("%w: invalid sessionID %q", ErrInvalidArgument, sessionID)
	}
	return wtPath, nil
}

func validateSessionID(sessionID string) error {
	if sessionID == "" || strings.TrimSpace(sessionID) != sessionID {
		return fmt.Errorf("%w: sessionID must not be empty", ErrInvalidArgument)
	}
	if sessionID == "." || sessionID == ".." || strings.HasPrefix(sessionID, "-") {
		return fmt.Errorf("%w: invalid sessionID %q", ErrInvalidArgument, sessionID)
	}
	if strings.ContainsAny(sessionID, "/\\\x00") || strings.Contains(sessionID, "..") {
		return fmt.Errorf("%w: invalid sessionID %q", ErrInvalidArgument, sessionID)
	}
	return nil
}

func parseWorktreeList(out []byte) []string {
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	return paths
}
