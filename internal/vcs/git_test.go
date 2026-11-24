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

func TestGitDriverStatusDiffAndReadBlob(t *testing.T) {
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

	// Modify tracked file (+2 lines, -1 line) and add an untracked file.
	updatedReadme := "line1\nline2-edited\nline3\nline4\n"
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte(updatedReadme), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "new.txt"), []byte("brand new\n"), 0o644); err != nil {
		t.Fatalf("write new.txt: %v", err)
	}

	status, err := driver.Status(ctx, repoDir)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if status.Branch != "main" {
		t.Errorf("Status.Branch = %q, want %q", status.Branch, "main")
	}
	byPath := make(map[string]vcs.FileStatus, len(status.Files))
	for _, f := range status.Files {
		byPath[f.Path] = f
	}
	if f, ok := byPath["README.md"]; !ok || f.Status != "modified" {
		t.Errorf("Status missing modified README.md; got %+v", status.Files)
	}
	if f, ok := byPath["new.txt"]; !ok || f.Status != "untracked" {
		t.Errorf("Status missing untracked new.txt; got %+v", status.Files)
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

	blob, err := driver.ReadBlob(ctx, repoDir, "HEAD", "README.md", 0)
	if err != nil {
		t.Fatalf("ReadBlob failed: %v", err)
	}
	if blob.Path != "README.md" {
		t.Errorf("ReadBlob.Path = %q, want %q", blob.Path, "README.md")
	}
	if blob.Truncated {
		t.Errorf("ReadBlob.Truncated = true, want false for small file")
	}
	if string(blob.Content) != initialReadme {
		t.Errorf("ReadBlob.Content = %q, want %q", string(blob.Content), initialReadme)
	}
}

func TestGitDriverDiffFileAndReadBlobTruncation(t *testing.T) {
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

	blob, err := driver.ReadBlob(ctx, repoDir, "HEAD", "large.txt", maxBytes)
	if err != nil {
		t.Fatalf("ReadBlob failed: %v", err)
	}
	if !blob.Truncated {
		t.Errorf("ReadBlob.Truncated = false, want true when blob exceeds %d bytes", maxBytes)
	}
	if len(blob.Content) == 0 || len(blob.Content) > maxBytes {
		t.Errorf("ReadBlob.Content length = %d, want in (0, %d]", len(blob.Content), maxBytes)
	}
	if !strings.HasPrefix(initial, string(blob.Content)) {
		t.Errorf("ReadBlob.Content is not a prefix of committed file")
	}
}

func TestGitDriverCommitRevertAndPush(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"app.txt": "v1\n",
	})
	bareDir := t.TempDir()
	runGit(t, bareDir, "init", "--bare")
	runGit(t, repoDir, "remote", "add", "origin", bareDir)

	driver := vcs.NewGitDriver()
	ctx := context.Background()

	initialSHA, err := driver.HeadSHA(ctx, repoDir)
	if err != nil {
		t.Fatalf("initial HeadSHA failed: %v", err)
	}

	// Commit a change.
	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatalf("write app.txt v2: %v", err)
	}
	newSHA, err := driver.Commit(ctx, repoDir, "bump app to v2", []string{"app.txt"})
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if newSHA == "" || newSHA == initialSHA {
		t.Fatalf("Commit SHA = %q, want new SHA distinct from %q", newSHA, initialSHA)
	}
	gotHead, err := driver.HeadSHA(ctx, repoDir)
	if err != nil {
		t.Fatalf("post-commit HeadSHA failed: %v", err)
	}
	if gotHead != newSHA {
		t.Errorf("HeadSHA = %q, want committed SHA %q", gotHead, newSHA)
	}

	// Modify then revert.
	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatalf("write app.txt dirty: %v", err)
	}
	if err := driver.Revert(ctx, repoDir, []string{"app.txt"}); err != nil {
		t.Fatalf("Revert failed: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(repoDir, "app.txt"))
	if err != nil {
		t.Fatalf("read app.txt after revert: %v", err)
	}
	if string(content) != "v2\n" {
		t.Errorf("app.txt after Revert = %q, want %q", string(content), "v2\n")
	}

	// Push to bare remote and confirm remote ref matches HEAD.
	if err := driver.Push(ctx, repoDir, "origin", "main"); err != nil {
		t.Fatalf("Push failed: %v", err)
	}
	remoteSHA := runGit(t, bareDir, "rev-parse", "refs/heads/main")
	if remoteSHA != newSHA {
		t.Errorf("remote main SHA = %q, want %q", remoteSHA, newSHA)
	}
}

func TestGitDriverDashPrefixedPathsCannotInjectFlags(t *testing.T) {
	const trickyPath = "--output=pwned.txt"
	repoDir := initTestRepo(t, map[string]string{
		trickyPath: "original\n",
	})

	driver := vcs.NewGitDriver()
	ctx := context.Background()

	// Modify the dash-prefixed file and diff it.
	if err := os.WriteFile(filepath.Join(repoDir, trickyPath), []byte("modified\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", trickyPath, err)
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

	// Revert the dash-prefixed file.
	if err := driver.Revert(ctx, repoDir, []string{trickyPath}); err != nil {
		t.Fatalf("Revert on dash-prefixed path failed: %v", err)
	}
	reverted, err := os.ReadFile(filepath.Join(repoDir, trickyPath))
	if err != nil {
		t.Fatalf("read %s after revert: %v", trickyPath, err)
	}
	if string(reverted) != "original\n" {
		t.Errorf("%s after Revert = %q, want %q", trickyPath, string(reverted), "original\n")
	}

	// Commit the dash-prefixed file.
	beforeSHA, err := driver.HeadSHA(ctx, repoDir)
	if err != nil {
		t.Fatalf("HeadSHA failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, trickyPath), []byte("committed\n"), 0o644); err != nil {
		t.Fatalf("write %s for commit: %v", trickyPath, err)
	}
	afterSHA, err := driver.Commit(ctx, repoDir, "update tricky file", []string{trickyPath})
	if err != nil {
		t.Fatalf("Commit on dash-prefixed path failed: %v", err)
	}
	if afterSHA == "" || afterSHA == beforeSHA {
		t.Errorf("Commit on %q did not advance HEAD: before=%q after=%q", trickyPath, beforeSHA, afterSHA)
	}
}

func TestGitDriverRespectsContextCancellationAndTimeout(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"a.txt": "hello\n",
	})
	driver := vcs.NewGitDriver()

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := driver.Status(canceledCtx, repoDir); !errors.Is(err, context.Canceled) {
		t.Errorf("Status with canceled ctx err = %v, want context.Canceled", err)
	}

	expiredCtx, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	if _, err := driver.HeadSHA(expiredCtx, repoDir); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("HeadSHA with expired ctx err = %v, want context.DeadlineExceeded", err)
	}
}
