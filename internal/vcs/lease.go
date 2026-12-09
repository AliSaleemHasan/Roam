package vcs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var ErrWorkingTreeBusy = errors.New("vcs: working tree busy")

type WriterLease struct {
	mu     sync.Mutex
	owners map[string]string
}

func NewWriterLease() *WriterLease {
	return &WriterLease{
		owners: make(map[string]string),
	}
}

func (l *WriterLease) Acquire(path, ownerID string) error {
	canonical, err := l.canonicalOwner(path, ownerID)
	if err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := heldByOther(l.owners, canonical, ownerID); err != nil {
		return err
	}
	l.owners[canonical] = ownerID
	return nil
}

func (l *WriterLease) Conflicts(path, ownerID string) error {
	canonical, err := l.canonicalOwner(path, ownerID)
	if err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	return heldByOther(l.owners, canonical, ownerID)
}

func (l *WriterLease) canonicalOwner(path, ownerID string) (string, error) {
	if strings.TrimSpace(ownerID) == "" {
		return "", fmt.Errorf("%w: ownerID must not be empty", ErrInvalidArgument)
	}
	return canonicalizePath(path)
}

func heldByOther(owners map[string]string, canonical, ownerID string) error {
	if existing, busy := owners[canonical]; busy && existing != ownerID {
		return fmt.Errorf("%w: %s held by %s", ErrWorkingTreeBusy, canonical, existing)
	}
	return nil
}

func (l *WriterLease) Release(path, ownerID string) {
	if strings.TrimSpace(ownerID) == "" {
		return
	}
	canonical, err := canonicalizePath(path)
	if err != nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if existing, ok := l.owners[canonical]; ok && existing == ownerID {
		delete(l.owners, canonical)
	}
}

func canonicalizePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, '\x00') {
		return "", fmt.Errorf("%w: path must not be empty", ErrInvalidArgument)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("%w: resolve path %q: %w", ErrInvalidArgument, path, err)
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err == nil {
		return resolved, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		if parentResolved, parentErr := filepath.EvalSymlinks(filepath.Dir(absPath)); parentErr == nil {
			return filepath.Join(parentResolved, filepath.Base(absPath)), nil
		}
		return filepath.Clean(absPath), nil
	}
	return "", fmt.Errorf("vcs: canonicalize path %q: %w", path, err)
}
