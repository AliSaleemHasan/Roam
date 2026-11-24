package vcs

import (
	"context"
	"errors"
)

var (
	ErrInvalidArgument = errors.New("vcs: invalid argument")
	ErrCommandFailed   = errors.New("vcs: command failed")
)

type FileStatus struct {
	Path   string
	Status string
}

type StatusResult struct {
	Branch string
	Files  []FileStatus
}

type FileDiffStat struct {
	Path      string
	Additions int
	Deletions int
	Binary    bool
}

type FileDiff struct {
	Path      string
	Hunk      string
	Truncated bool
}

type BlobResult struct {
	Path      string
	Content   []byte
	Truncated bool
}

type VCS interface {
	Status(ctx context.Context, repoDir string) (StatusResult, error)
	DiffStat(ctx context.Context, repoDir string) ([]FileDiffStat, error)
	DiffFile(ctx context.Context, repoDir, path string, maxBytes int) (FileDiff, error)
	ReadBlob(ctx context.Context, repoDir, rev, path string, maxBytes int) (BlobResult, error)
	Commit(ctx context.Context, repoDir, message string, paths []string) (string, error)
	Push(ctx context.Context, repoDir, remote, branch string) error
	Revert(ctx context.Context, repoDir string, paths []string) error
	HeadSHA(ctx context.Context, repoDir string) (string, error)
}
