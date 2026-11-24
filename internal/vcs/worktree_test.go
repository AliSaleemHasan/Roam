package vcs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func worktreePaths(t *testing.T, repoDir string) map[string]struct{} {
	t.Helper()
	out := runGit(t, repoDir, "worktree", "list", "--porcelain")
	paths := make(map[string]struct{})
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "worktree ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			if resolved, err := filepath.EvalSymlinks(p); err == nil {
				p = resolved
			}
			paths[p] = struct{}{}
		}
	}
	return paths
}

func resolvePath(t *testing.T, p string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return resolved
}

func TestWorktreeManagerParallelIsolationOnDirtyRepo(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	repoDir := initTestRepo(t, map[string]string{
		"main.go": "package main\n",
	})

	// Dirty the main checkout with both a tracked modification and an untracked file.
	dirtyTracked := "package main\n// uncommitted editor change\n"
	if err := os.WriteFile(filepath.Join(repoDir, "main.go"), []byte(dirtyTracked), 0o644); err != nil {
		t.Fatalf("write dirty main.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "scratch.txt"), []byte("untracked\n"), 0o644); err != nil {
		t.Fatalf("write scratch.txt: %v", err)
	}

	mgr := vcs.NewWorktreeManager("")
	ctx := context.Background()

	wtA, err := mgr.Create(ctx, repoDir, "sess-a", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-a failed: %v", err)
	}
	wtB, err := mgr.Create(ctx, repoDir, "sess-b", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-b failed: %v", err)
	}

	wantA := filepath.Join(fakeHome, ".roam", "worktrees", "sess-a")
	wantB := filepath.Join(fakeHome, ".roam", "worktrees", "sess-b")
	if wtA != wantA {
		t.Errorf("wtA = %q, want %q", wtA, wantA)
	}
	if wtB != wantB {
		t.Errorf("wtB = %q, want %q", wtB, wantB)
	}

	// Main checkout dirty state must remain untouched.
	gotMain, err := os.ReadFile(filepath.Join(repoDir, "main.go"))
	if err != nil {
		t.Fatalf("read main.go in main checkout: %v", err)
	}
	if string(gotMain) != dirtyTracked {
		t.Errorf("main checkout main.go was disturbed: got %q, want %q", string(gotMain), dirtyTracked)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "scratch.txt")); err != nil {
		t.Errorf("main checkout untracked scratch.txt missing: %v", err)
	}

	// Worktrees must reflect clean HEAD without main checkout's dirty edits or untracked files.
	for _, wt := range []string{wtA, wtB} {
		content, err := os.ReadFile(filepath.Join(wt, "main.go"))
		if err != nil {
			t.Fatalf("read main.go in %s: %v", wt, err)
		}
		if string(content) != "package main\n" {
			t.Errorf("worktree %s main.go = %q, want committed content", wt, string(content))
		}
		if _, err := os.Stat(filepath.Join(wt, "scratch.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %s leaked untracked scratch.txt (err=%v)", wt, err)
		}
	}

	// Editing inside sess-a must stay isolated from sess-b and the main checkout.
	if err := os.WriteFile(filepath.Join(wtA, "only-a.txt"), []byte("from a\n"), 0o644); err != nil {
		t.Fatalf("write only-a.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wtB, "only-a.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sess-b saw sess-a's file (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "only-a.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("main checkout saw sess-a's file (err=%v)", err)
	}

	listed := worktreePaths(t, repoDir)
	for _, wt := range []string{wtA, wtB} {
		if _, ok := listed[resolvePath(t, wt)]; !ok {
			t.Errorf("git worktree list missing %s; got %v", wt, listed)
		}
	}
}

func TestWorktreeManagerRemoveAndPruneStale(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"README.md": "hello\n",
	})
	mgr := vcs.NewWorktreeManager(t.TempDir())
	ctx := context.Background()

	wtRemove, err := mgr.Create(ctx, repoDir, "sess-remove", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-remove failed: %v", err)
	}
	wtStale, err := mgr.Create(ctx, repoDir, "sess-stale", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-stale failed: %v", err)
	}
	wtVanished, err := mgr.Create(ctx, repoDir, "sess-vanished", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-vanished failed: %v", err)
	}
	wtActive, err := mgr.Create(ctx, repoDir, "sess-active", "HEAD")
	if err != nil {
		t.Fatalf("Create sess-active failed: %v", err)
	}

	// Remove deletes the worktree directory and its git worktree entry.
	if err := mgr.Remove(ctx, repoDir, "sess-remove"); err != nil {
		t.Fatalf("Remove sess-remove failed: %v", err)
	}
	if _, err := os.Stat(wtRemove); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sess-remove directory still exists after Remove (err=%v)", err)
	}
	listed := worktreePaths(t, repoDir)
	if _, ok := listed[resolvePath(t, wtRemove)]; ok {
		t.Errorf("git worktree list still contains removed worktree %s", wtRemove)
	}

	// Simulate an out-of-band deleted directory for sess-vanished, then prune stale worktrees.
	vanishedResolved := resolvePath(t, wtVanished)
	if err := os.RemoveAll(wtVanished); err != nil {
		t.Fatalf("remove vanished worktree dir: %v", err)
	}
	if err := mgr.PruneStale(ctx, repoDir, []string{"sess-active"}); err != nil {
		t.Fatalf("PruneStale failed: %v", err)
	}

	if _, err := os.Stat(wtStale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sess-stale directory still exists after PruneStale (err=%v)", err)
	}
	if _, err := os.Stat(wtActive); err != nil {
		t.Errorf("sess-active directory was unexpectedly removed: %v", err)
	}

	listed = worktreePaths(t, repoDir)
	if _, ok := listed[resolvePath(t, wtStale)]; ok {
		t.Errorf("git worktree list still contains stale worktree %s", wtStale)
	}
	if _, ok := listed[vanishedResolved]; ok {
		t.Errorf("git worktree list still contains vanished worktree %s", vanishedResolved)
	}
	if _, ok := listed[resolvePath(t, wtActive)]; !ok {
		t.Errorf("git worktree list missing active worktree %s", wtActive)
	}
}

func TestWorktreeManagerRejectsUnsafeSessionIDAndRef(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"a.txt": "ok\n",
	})
	baseDir := t.TempDir()
	mgr := vcs.NewWorktreeManager(baseDir)
	ctx := context.Background()

	for _, badID := range []string{"", "../escape", "nested/id", "-dash"} {
		if _, err := mgr.Create(ctx, repoDir, badID, "HEAD"); !errors.Is(err, vcs.ErrInvalidArgument) {
			t.Errorf("Create with sessionID %q err = %v, want ErrInvalidArgument", badID, err)
		}
	}
	if _, err := mgr.Create(ctx, repoDir, "valid-session", "--orphan"); !errors.Is(err, vcs.ErrInvalidArgument) {
		t.Errorf("Create with dash-prefixed baseRef err = %v, want ErrInvalidArgument", err)
	}
}

func TestWriterLeaseCanonicalPathAndConcurrency(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "repo")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	linkDir := filepath.Join(root, "repo-link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink repo: %v", err)
	}

	leases := vcs.NewWriterLease()

	if err := leases.Acquire(realDir, "sess-1"); err != nil {
		t.Fatalf("initial Acquire failed: %v", err)
	}
	// Second writer on symlink pointing to the same canonical path must fail with ErrWorkingTreeBusy.
	if err := leases.Acquire(linkDir, "sess-2"); !errors.Is(err, vcs.ErrWorkingTreeBusy) {
		t.Fatalf("Acquire via symlink err = %v, want ErrWorkingTreeBusy", err)
	}

	// Releasing by a non-owner must not drop sess-1's lease.
	leases.Release(linkDir, "sess-2")
	if err := leases.Acquire(realDir, "sess-2"); !errors.Is(err, vcs.ErrWorkingTreeBusy) {
		t.Fatalf("Acquire after non-owner Release err = %v, want ErrWorkingTreeBusy", err)
	}

	// Releasing by the owner frees the path for the next writer.
	leases.Release(linkDir, "sess-1")

	const contenders = 16
	var winners atomic.Int32
	var busy atomic.Int32
	var unexpected atomic.Int32

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(contenders)
	for i := range contenders {
		path := realDir
		if i%2 == 1 {
			path = linkDir
		}
		owner := "contender-" + string(rune('a'+i))
		go func(p, id string) {
			defer wg.Done()
			<-start
			err := leases.Acquire(p, id)
			switch {
			case err == nil:
				winners.Add(1)
			case errors.Is(err, vcs.ErrWorkingTreeBusy):
				busy.Add(1)
			default:
				unexpected.Add(1)
			}
		}(path, owner)
	}
	close(start)
	wg.Wait()

	if winners.Load() != 1 || busy.Load() != contenders-1 || unexpected.Load() != 0 {
		t.Errorf("concurrent Acquire: winners=%d busy=%d unexpected=%d, want 1/%d/0",
			winners.Load(), busy.Load(), unexpected.Load(), contenders-1)
	}
}
