package vcs

import (
	"context"
	"errors"
)

var (
	ErrInvalidArgument = errors.New("vcs: invalid argument")
	ErrCommandFailed   = errors.New("vcs: command failed")
)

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

type VCS interface {
	DiffStat(ctx context.Context, repoDir string) ([]FileDiffStat, error)
	DiffFile(ctx context.Context, repoDir, path string, maxBytes int) (FileDiff, error)
	HeadSHA(ctx context.Context, repoDir string) (string, error)
}
