package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrWorkspacePathRejected = errors.New("workspace path outside allowed roots")

func ValidateWorkspacePath(roots []string, target string) (string, error) {
	if len(roots) == 0 {
		return "", fmt.Errorf("%w: no workspace roots configured", ErrWorkspacePathRejected)
	}
	if strings.TrimSpace(target) == "" || strings.ContainsRune(target, 0) {
		return "", fmt.Errorf("%w: empty or invalid target path", ErrWorkspacePathRejected)
	}

	resolvedTarget, err := resolveCanonicalPath(target)
	if err != nil {
		return "", fmt.Errorf("resolve target path %q: %w", target, err)
	}

	for _, root := range roots {
		if strings.TrimSpace(root) == "" || strings.ContainsRune(root, 0) {
			continue
		}
		resolvedRoot, err := resolveCanonicalPath(root)
		if err != nil {
			continue
		}
		if isWithinRoot(resolvedRoot, resolvedTarget) {
			return resolvedTarget, nil
		}
	}

	return "", fmt.Errorf("%w: %q", ErrWorkspacePathRejected, target)
}

func resolveCanonicalPath(path string) (string, error) {
	cleaned := filepath.Clean(path)
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", err
	}

	cur := abs
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		info, lstatErr := os.Lstat(cur)
		if lstatErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("%w: dangling symlink %q", ErrWorkspacePathRejected, cur)
			}
			return "", fmt.Errorf("%w: unable to resolve %q", ErrWorkspacePathRejected, cur)
		}
		if !errors.Is(lstatErr, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %w", ErrWorkspacePathRejected, lstatErr)
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

func isWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
