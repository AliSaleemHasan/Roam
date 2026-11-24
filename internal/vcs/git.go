package vcs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	defaultLocalTimeout   = 15 * time.Second
	defaultRemoteTimeout  = 60 * time.Second
	defaultMaxOutputBytes = 2 << 20
	maxMetadataBytes      = 8 << 20
	maxStderrBytes        = 8 << 10
)

type GitDriver struct {
	gitBin        string
	localTimeout  time.Duration
	remoteTimeout time.Duration
	maxBytes      int
}

func NewGitDriver() *GitDriver {
	return &GitDriver{
		gitBin:        "git",
		localTimeout:  defaultLocalTimeout,
		remoteTimeout: defaultRemoteTimeout,
		maxBytes:      defaultMaxOutputBytes,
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

func (d *GitDriver) Status(ctx context.Context, repoDir string) (StatusResult, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return StatusResult{}, err
	}
	out, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxMetadataBytes, "status", "--porcelain=v1", "-b", "-z")
	if err != nil {
		return StatusResult{}, err
	}
	return parsePorcelainStatus(out), nil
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

func (d *GitDriver) ReadBlob(ctx context.Context, repoDir, rev, path string, maxBytes int) (BlobResult, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return BlobResult{}, err
	}
	if err := validateRef("rev", rev); err != nil {
		return BlobResult{}, err
	}
	if err := validatePath(path); err != nil {
		return BlobResult{}, err
	}
	limit := d.effectiveLimit(maxBytes)
	out, truncated, err := d.runBounded(ctx, repoDir, d.localTimeout, limit, "cat-file", "blob", rev+":"+path)
	if err != nil {
		return BlobResult{}, err
	}
	return BlobResult{
		Path:      path,
		Content:   out,
		Truncated: truncated,
	}, nil
}

func (d *GitDriver) Commit(ctx context.Context, repoDir, message string, paths []string) (string, error) {
	if err := validateRepoDir(repoDir); err != nil {
		return "", err
	}
	if strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("%w: commit message must not be empty", ErrInvalidArgument)
	}
	if len(paths) > 0 {
		if err := validatePaths(paths); err != nil {
			return "", err
		}
		addArgs := append([]string{"add", "--"}, paths...)
		if _, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxStderrBytes, addArgs...); err != nil {
			return "", err
		}
	}

	commitArgs := []string{"commit", "-m", message}
	if len(paths) > 0 {
		commitArgs = append(commitArgs, "--")
		commitArgs = append(commitArgs, paths...)
	}
	if _, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxStderrBytes, commitArgs...); err != nil {
		return "", err
	}
	return d.HeadSHA(ctx, repoDir)
}

func (d *GitDriver) Revert(ctx context.Context, repoDir string, paths []string) error {
	if err := validateRepoDir(repoDir); err != nil {
		return err
	}
	if err := validatePaths(paths); err != nil {
		return err
	}
	args := append([]string{"checkout", "HEAD", "--"}, paths...)
	_, _, err := d.runBounded(ctx, repoDir, d.localTimeout, maxStderrBytes, args...)
	return err
}

func (d *GitDriver) Push(ctx context.Context, repoDir, remote, branch string) error {
	if err := validateRepoDir(repoDir); err != nil {
		return err
	}
	if err := validateRef("remote", remote); err != nil {
		return err
	}
	if err := validateRef("branch", branch); err != nil {
		return err
	}
	_, _, err := d.runBounded(ctx, repoDir, d.remoteTimeout, maxStderrBytes, "push", "--", remote, branch)
	return err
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

func validatePaths(paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("%w: paths must not be empty", ErrInvalidArgument)
	}
	for _, p := range paths {
		if err := validatePath(p); err != nil {
			return err
		}
	}
	return nil
}

func validateRef(name, value string) error {
	if value == "" || strings.HasPrefix(value, "-") || strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("%w: invalid %s %q", ErrInvalidArgument, name, value)
	}
	return nil
}

func parsePorcelainStatus(out []byte) StatusResult {
	res := StatusResult{}
	tokens := bytes.Split(out, []byte{0})
	for i := 0; i < len(tokens); i++ {
		entry := string(tokens[i])
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, "## ") {
			res.Branch = parseStatusBranch(strings.TrimPrefix(entry, "## "))
			continue
		}
		if len(entry) < 4 {
			continue
		}
		xy := entry[:2]
		path := entry[3:]
		if xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C' {
			i++
		}
		res.Files = append(res.Files, FileStatus{
			Path:   path,
			Status: mapPorcelainStatus(xy),
		})
	}
	return res
}

func parseStatusBranch(raw string) string {
	raw = strings.TrimPrefix(raw, "No commits yet on ")
	raw = strings.TrimPrefix(raw, "Initial commit on ")
	if idx := strings.Index(raw, "..."); idx >= 0 {
		raw = raw[:idx]
	}
	if raw == "HEAD (no branch)" {
		return ""
	}
	return raw
}

func mapPorcelainStatus(xy string) string {
	switch xy {
	case "??":
		return "untracked"
	case "!!":
		return "ignored"
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return "conflicted"
	}
	x, y := xy[0], xy[1]
	switch {
	case x == 'R' || y == 'R':
		return "renamed"
	case x == 'C' || y == 'C':
		return "copied"
	case x == 'A' || y == 'A':
		return "added"
	case x == 'D' || y == 'D':
		return "deleted"
	case x == 'M' || y == 'M' || x == 'T' || y == 'T':
		return "modified"
	default:
		return "modified"
	}
}

func parseNumstat(out []byte) ([]FileDiffStat, error) {
	var stats []FileDiffStat
	tokens := bytes.Split(out, []byte{0})
	for i := 0; i < len(tokens); i++ {
		tok := string(tokens[i])
		if tok == "" {
			continue
		}
		parts := strings.SplitN(tok, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		addStr, delStr, path := parts[0], parts[1], parts[2]
		if path == "" {
			if i+2 >= len(tokens) {
				break
			}
			path = string(tokens[i+2])
			i += 2
		}
		stat := FileDiffStat{Path: path}
		if addStr == "-" && delStr == "-" {
			stat.Binary = true
		} else {
			adds, err := strconv.Atoi(addStr)
			if err != nil {
				return nil, fmt.Errorf("parse diff additions for %q: %w", path, err)
			}
			dels, err := strconv.Atoi(delStr)
			if err != nil {
				return nil, fmt.Errorf("parse diff deletions for %q: %w", path, err)
			}
			stat.Additions = adds
			stat.Deletions = dels
		}
		stats = append(stats, stat)
	}
	return stats, nil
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
