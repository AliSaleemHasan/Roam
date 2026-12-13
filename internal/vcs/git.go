package vcs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultLocalTimeout   = 15 * time.Second
	defaultMaxOutputBytes = 2 << 20
	maxMetadataBytes      = 8 << 20
	maxStderrBytes        = 8 << 10
)

type GitDriver struct {
	gitBin       string
	localTimeout time.Duration
	maxBytes     int
}

func NewGitDriver() *GitDriver {
	return &GitDriver{
		gitBin:       "git",
		localTimeout: defaultLocalTimeout,
		maxBytes:     defaultMaxOutputBytes,
	}
}

func (d *GitDriver) HeadSHA(ctx context.Context, repoDir string) (string, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return "", err
	}
	out, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxStderrBytes, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (d *GitDriver) DiffStat(ctx context.Context, repoDir string) ([]FileDiffStat, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return nil, err
	}
	out, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxMetadataBytes, "diff", "--numstat", "-z")
	if err != nil {
		return nil, err
	}
	return parseNumstat(out)
}

func (d *GitDriver) DiffFile(ctx context.Context, repoDir, path string, maxBytes int) (FileDiff, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return FileDiff{}, err
	}
	if err := validatePath(path); err != nil {
		return FileDiff{}, err
	}
	limit := d.effectiveLimit(maxBytes)
	out, truncated, err := d.runBounded(ctx, repoDir, d.localTimeout, limit, "diff", "--", path)
	if err != nil {
		return FileDiff{}, err
	}
	return FileDiff{
		Path:      path,
		Hunk:      string(out),
		Truncated: truncated,
	}, nil
}

func (d *GitDriver) effectiveLimit(maxBytes int) int {
	if maxBytes > 0 {
		return maxBytes
	}
	return d.maxBytes
}

func (d *GitDriver) runBounded(ctx context.Context, repoDir string, timeout time.Duration, maxBytes int, args ...string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, d.gitBin, args...)
	cmd.Dir = repoDir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	stderr := &limitedBuffer{limit: maxStderrBytes}
	cmd.Stderr = stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, fmt.Errorf("%w: stdout pipe: %w", ErrCommandFailed, err)
	}
	if err := cmd.Start(); err != nil {
		if ctxErr := firstContextErr(ctx, cmdCtx); ctxErr != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrCommandFailed, ctxErr)
		}
		return nil, false, fmt.Errorf("%w: start git %s: %w", ErrCommandFailed, args[0], err)
	}

	data, readErr := io.ReadAll(io.LimitReader(stdout, int64(maxBytes)+1))
	if readErr != nil {
		cancel()
		_ = cmd.Wait()
		if ctxErr := firstContextErr(ctx, cmdCtx); ctxErr != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrCommandFailed, ctxErr)
		}
		return nil, false, fmt.Errorf("%w: read git %s output: %w", ErrCommandFailed, args[0], readErr)
	}

	if len(data) > maxBytes {
		data = data[:maxBytes]
		cancel()
		_ = cmd.Wait()
		if err := ctx.Err(); err != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrCommandFailed, err)
		}
		return data, true, nil
	}

	if waitErr := cmd.Wait(); waitErr != nil {
		if ctxErr := firstContextErr(ctx, cmdCtx); ctxErr != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrCommandFailed, ctxErr)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, false, fmt.Errorf("%w: git %s: %w: %s", ErrCommandFailed, args[0], waitErr, msg)
		}
		return nil, false, fmt.Errorf("%w: git %s: %w", ErrCommandFailed, args[0], waitErr)
	}

	return data, false, nil
}

func firstContextErr(parent, derived context.Context) error {
	if err := parent.Err(); err != nil {
		return err
	}
	return derived.Err()
}

func validateRepoDir(repoDir string) error {
	if strings.TrimSpace(repoDir) == "" || strings.ContainsRune(repoDir, '\x00') {
		return fmt.Errorf("%w: repoDir must not be empty", ErrInvalidArgument)
	}
	return nil
}

func validatePath(path string) error {
	if path == "" || strings.ContainsRune(path, '\x00') {
		return fmt.Errorf("%w: path must not be empty", ErrInvalidArgument)
	}
	return nil
}

func validateRef(name, value string) error {
	if value == "" || strings.HasPrefix(value, "-") || strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("%w: invalid %s %q", ErrInvalidArgument, name, value)
	}
	return nil
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}
