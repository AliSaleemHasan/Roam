package vcs_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

var _ vcs.VCS = (*vcs.GitDriver)(nil)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\noutput: %s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func initTestRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "Roam Test")
	runGit(t, dir, "config", "user.email", "test@roam.local")
	runGit(t, dir, "config", "commit.gpgsign", "false")

	for name, content := range files {
		fullPath := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		runGit(t, dir, "add", "--", name)
	}
	runGit(t, dir, "commit", "-m", "initial commit")
	return dir
}

func TestGitDriverHeadSHAAndDiff(t *testing.T) {
	initialReadme := "line1\nline2\nline3\n"
	repoDir := initTestRepo(t, map[string]string{
		"README.md": initialReadme,
		"notes.txt": "unchanged\n",
	})

	driver := vcs.NewGitDriver()
	ctx := context.Background()

	headSHA, err := driver.HeadSHA(ctx, repoDir)
	if err != nil {
		t.Fatalf("HeadSHA failed: %v", err)
	}
	wantSHA := runGit(t, repoDir, "rev-parse", "HEAD")
	if headSHA != wantSHA || len(headSHA) != 40 {
		t.Fatalf("HeadSHA = %q, want %q", headSHA, wantSHA)
	}

	updatedReadme := "line1\nline2-edited\nline3\nline4\n"
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte(updatedReadme), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "new.txt"), []byte("brand new\n"), 0o644); err != nil {
		t.Fatalf("write new.txt: %v", err)
	}

	stats, err := driver.DiffStat(ctx, repoDir)
	if err != nil {
		t.Fatalf("DiffStat failed: %v", err)
	}
	if len(stats) != 1 {
		t.Fatalf("DiffStat len = %d, want 1; got %+v", len(stats), stats)
	}
	if stats[0].Path != "README.md" || stats[0].Additions != 2 || stats[0].Deletions != 1 || stats[0].Binary {
		t.Errorf("DiffStat[0] = %+v, want {Path:README.md Additions:2 Deletions:1 Binary:false}", stats[0])
	}

	diff, err := driver.DiffFile(ctx, repoDir, "README.md", 0)
	if err != nil {
		t.Fatalf("DiffFile failed: %v", err)
	}
	if diff.Path != "README.md" {
		t.Errorf("DiffFile.Path = %q, want %q", diff.Path, "README.md")
	}
	if diff.Truncated {
		t.Errorf("DiffFile.Truncated = true, want false for small diff")
	}
	if !strings.Contains(diff.Hunk, "-line2") || !strings.Contains(diff.Hunk, "+line2-edited") || !strings.Contains(diff.Hunk, "+line4") {
		t.Errorf("DiffFile.Hunk missing expected diff lines:\n%s", diff.Hunk)
	}
}

func TestGitDriverDiffFileTruncation(t *testing.T) {
	initial := strings.Repeat("alpha-line-0123456789\n", 100)
	repoDir := initTestRepo(t, map[string]string{
		"large.txt": initial,
	})

	updated := strings.Repeat("beta-line-9876543210\n", 100)
	if err := os.WriteFile(filepath.Join(repoDir, "large.txt"), []byte(updated), 0o644); err != nil {
		t.Fatalf("write large.txt: %v", err)
	}

	driver := vcs.NewGitDriver()
	ctx := context.Background()
	const maxBytes = 128

	diff, err := driver.DiffFile(ctx, repoDir, "large.txt", maxBytes)
	if err != nil {
		t.Fatalf("DiffFile failed: %v", err)
	}
	if !diff.Truncated {
		t.Errorf("DiffFile.Truncated = false, want true when diff exceeds %d bytes", maxBytes)
	}
	if len(diff.Hunk) == 0 || len(diff.Hunk) > maxBytes {
		t.Errorf("DiffFile.Hunk length = %d, want in (0, %d]", len(diff.Hunk), maxBytes)
	}
}

func TestGitDriverDashPrefixedPathsCannotInjectFlags(t *testing.T) {
	const trickyPath = "--output=pwned.txt"
	repoDir := initTestRepo(t, map[string]string{
		trickyPath: "original\n",
	})

	driver := vcs.NewGitDriver()
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(repoDir, trickyPath), []byte("modified\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", trickyPath, err)
	}

	stats, err := driver.DiffStat(ctx, repoDir)
	if err != nil {
		t.Fatalf("DiffStat on dash-prefixed path failed: %v", err)
	}
	if len(stats) != 1 || stats[0].Path != trickyPath {
		t.Errorf("DiffStat = %+v, want single entry for %q", stats, trickyPath)
	}

	diff, err := driver.DiffFile(ctx, repoDir, trickyPath, 0)
	if err != nil {
		t.Fatalf("DiffFile on dash-prefixed path failed: %v", err)
	}
	if !strings.Contains(diff.Hunk, "-original") || !strings.Contains(diff.Hunk, "+modified") {
		t.Errorf("DiffFile.Hunk for %q missing expected diff:\n%s", trickyPath, diff.Hunk)
	}
	if _, statErr := os.Stat(filepath.Join(repoDir, "pwned.txt")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("flag injection occurred: pwned.txt was created (stat err: %v)", statErr)
	}
}

func TestGitDriverRespectsContextCancellationAndTimeout(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"a.txt": "hello\n",
	})
	driver := vcs.NewGitDriver()

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := driver.DiffStat(canceledCtx, repoDir); !errors.Is(err, context.Canceled) {
		t.Errorf("DiffStat with canceled ctx err = %v, want context.Canceled", err)
	}

	expiredCtx, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	if _, err := driver.HeadSHA(expiredCtx, repoDir); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("HeadSHA with expired ctx err = %v, want context.DeadlineExceeded", err)
	}
}
