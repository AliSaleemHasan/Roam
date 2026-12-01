package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func initCommitlessGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init -b main failed: %v\n%s", err, string(out))
	}
	check := exec.Command("git", "-C", dir, "rev-parse", "--verify", "HEAD")
	if out, err := check.CombinedOutput(); err == nil {
		t.Fatalf("expected commitless git repo to have no HEAD, got %s", strings.TrimSpace(string(out)))
	}
	return dir
}

func assertOutsideGitRepo(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--is-inside-work-tree")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("expected %s to be outside any git repository, got %q", dir, strings.TrimSpace(string(out)))
	}
}

func newOptionalVCSEngine(t *testing.T) (*SessionEngine, *store.SQLiteStore, *fakeProvider) {
	t.Helper()
	st := openMemoryStore(t)
	provider := newFakeProvider()
	eng := NewSessionEngine(EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"fake": provider},
		FlushInterval: DefaultFlushInterval,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	return eng, st, provider
}

func TestSessionEngineOptionalVCS(t *testing.T) {
	t.Run("plain_non_git_folder", func(t *testing.T) {
		ctx := context.Background()
		projPath := t.TempDir()
		assertOutsideGitRepo(t, projPath)

		eng, st, provider := newOptionalVCSEngine(t)
		if err := st.CreateProject(ctx, store.Project{
			ID:      "proj-plain",
			Name:    "plain-notes",
			Path:    projPath,
			VCSType: "none",
		}); err != nil {
			t.Fatalf("CreateProject: %v", err)
		}

		// Default UseWorktree (nil -> true) must fall back cleanly to in-place execution.
		sess1, err := eng.Create(ctx, CreateRequest{
			SessionID: "sess-plain-1",
			ProjectID: "proj-plain",
			AgentID:   "fake",
			ModelID:   "m-1",
		})
		if err != nil {
			t.Fatalf("Create(sess-plain-1) on plain folder failed: %v", err)
		}
		if sess1.WorktreePath != "" {
			t.Fatalf("sess1.WorktreePath = %q, want empty string", sess1.WorktreePath)
		}

		// Writer lease must be held while sess1 is active.
		if _, err := eng.Create(ctx, CreateRequest{
			SessionID:   "sess-plain-busy",
			ProjectID:   "proj-plain",
			AgentID:     "fake",
			ModelID:     "m-1",
			UseWorktree: boolPtr(true),
		}); !errors.Is(err, ErrWorkingTreeBusy) {
			t.Fatalf("concurrent Create on plain folder error = %v, want %v", err, ErrWorkingTreeBusy)
		}

		if err := eng.SendInput(ctx, sess1.ID, agent.Input{Text: "draft note"}); err != nil {
			t.Fatalf("SendInput(sess-plain-1): %v", err)
		}
		if got := provider.recordedInputs(sess1.ID); len(got) != 1 || got[0].Text != "draft note" {
			t.Fatalf("recordedInputs(sess-plain-1) = %+v, want [draft note]", got)
		}

		if err := eng.Stop(ctx, sess1.ID); err != nil {
			t.Fatalf("Stop(sess-plain-1) on plain folder failed: %v", err)
		}

		gotSess1, err := eng.Get(ctx, sess1.ID)
		if err != nil {
			t.Fatalf("Get(sess-plain-1): %v", err)
		}
		if gotSess1.Status != string(agent.StatePausedResumable) {
			t.Fatalf("sess1 status = %q, want %q", gotSess1.Status, agent.StatePausedResumable)
		}

		cp, err := st.LatestCheckpoint(ctx, sess1.ID)
		if err != nil {
			t.Fatalf("LatestCheckpoint(sess-plain-1): %v", err)
		}
		if cp.GitHeadSHA != "" || cp.DiffPatch != "" {
			t.Fatalf("expected empty git fields in non-git checkpoint, got head=%q diff=%q", cp.GitHeadSHA, cp.DiffPatch)
		}

		// Stopping sess1 must release the writer lease so a second session can run cleanly.
		sess2, err := eng.Create(ctx, CreateRequest{
			SessionID:   "sess-plain-2",
			ProjectID:   "proj-plain",
			AgentID:     "fake",
			ModelID:     "m-1",
			UseWorktree: boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Create(sess-plain-2) after Stop failed (lease leaked?): %v", err)
		}
		if sess2.WorktreePath != "" {
			t.Fatalf("sess2.WorktreePath = %q, want empty string", sess2.WorktreePath)
		}
		if err := eng.SendInput(ctx, sess2.ID, agent.Input{Text: "second note"}); err != nil {
			t.Fatalf("SendInput(sess-plain-2): %v", err)
		}
		if err := eng.Stop(ctx, sess2.ID); err != nil {
			t.Fatalf("Stop(sess-plain-2): %v", err)
		}
	})

	t.Run("commitless_git_repo", func(t *testing.T) {
		ctx := context.Background()
		projPath := initCommitlessGitRepo(t)

		eng, st, provider := newOptionalVCSEngine(t)
		seedProject(t, st, "proj-empty-git", projPath)

		// Default UseWorktree (nil -> true) must fall back cleanly when HEAD does not exist.
		sess1, err := eng.Create(ctx, CreateRequest{
			SessionID: "sess-empty-git-1",
			ProjectID: "proj-empty-git",
			AgentID:   "fake",
			ModelID:   "m-1",
		})
		if err != nil {
			t.Fatalf("Create(sess-empty-git-1) on commitless git repo failed: %v", err)
		}
		if sess1.WorktreePath != "" {
			t.Fatalf("sess1.WorktreePath = %q, want empty string", sess1.WorktreePath)
		}

		// Writer lease must be held while sess1 is active.
		if _, err := eng.Create(ctx, CreateRequest{
			SessionID:   "sess-empty-git-busy",
			ProjectID:   "proj-empty-git",
			AgentID:     "fake",
			ModelID:     "m-1",
			UseWorktree: boolPtr(true),
		}); !errors.Is(err, ErrWorkingTreeBusy) {
			t.Fatalf("concurrent Create on commitless git repo error = %v, want %v", err, ErrWorkingTreeBusy)
		}

		if err := eng.SendInput(ctx, sess1.ID, agent.Input{Text: "init note"}); err != nil {
			t.Fatalf("SendInput(sess-empty-git-1): %v", err)
		}
		if got := provider.recordedInputs(sess1.ID); len(got) != 1 || got[0].Text != "init note" {
			t.Fatalf("recordedInputs(sess-empty-git-1) = %+v, want [init note]", got)
		}

		if err := eng.Stop(ctx, sess1.ID); err != nil {
			t.Fatalf("Stop(sess-empty-git-1) on commitless git repo failed: %v", err)
		}

		gotSess1, err := eng.Get(ctx, sess1.ID)
		if err != nil {
			t.Fatalf("Get(sess-empty-git-1): %v", err)
		}
		if gotSess1.Status != string(agent.StatePausedResumable) {
			t.Fatalf("sess1 status = %q, want %q", gotSess1.Status, agent.StatePausedResumable)
		}

		cp, err := st.LatestCheckpoint(ctx, sess1.ID)
		if err != nil {
			t.Fatalf("LatestCheckpoint(sess-empty-git-1): %v", err)
		}
		if cp.GitHeadSHA != "" || cp.DiffPatch != "" {
			t.Fatalf("expected empty git fields in commitless checkpoint, got head=%q diff=%q", cp.GitHeadSHA, cp.DiffPatch)
		}

		// Stopping sess1 must release the writer lease so a second session can run cleanly.
		sess2, err := eng.Create(ctx, CreateRequest{
			SessionID:   "sess-empty-git-2",
			ProjectID:   "proj-empty-git",
			AgentID:     "fake",
			ModelID:     "m-1",
			UseWorktree: boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Create(sess-empty-git-2) after Stop failed (lease leaked?): %v", err)
		}
		if sess2.WorktreePath != "" {
			t.Fatalf("sess2.WorktreePath = %q, want empty string", sess2.WorktreePath)
		}
		if err := eng.SendInput(ctx, sess2.ID, agent.Input{Text: "follow-up note"}); err != nil {
			t.Fatalf("SendInput(sess-empty-git-2): %v", err)
		}
		if err := eng.Stop(ctx, sess2.ID); err != nil {
			t.Fatalf("Stop(sess-empty-git-2): %v", err)
		}
	})

	t.Run("committed_git_repo", func(t *testing.T) {
		ctx := context.Background()
		projPath := initGitRepo(t)

		eng, st, provider := newOptionalVCSEngine(t)
		seedProject(t, st, "proj-committed", projPath)

		sess, err := eng.Create(ctx, CreateRequest{
			SessionID:   "sess-committed-1",
			ProjectID:   "proj-committed",
			AgentID:     "fake",
			ModelID:     "m-1",
			UseWorktree: boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Create(sess-committed-1): %v", err)
		}
		if sess.WorktreePath == "" || sess.WorktreePath == projPath {
			t.Fatalf("sess.WorktreePath = %q, want a distinct worktree path (project=%q)", sess.WorktreePath, projPath)
		}
		if info, err := os.Stat(sess.WorktreePath); err != nil || !info.IsDir() {
			t.Fatalf("worktree path %q is not an existing directory: err=%v", sess.WorktreePath, err)
		}

		const editMarker = "optional-vcs-tracked-change"
		if err := os.WriteFile(filepath.Join(sess.WorktreePath, "README.md"), []byte("# repo\n"+editMarker+"\n"), 0o644); err != nil {
			t.Fatalf("write tracked edit: %v", err)
		}
		if err := os.WriteFile(filepath.Join(sess.WorktreePath, "scratch.txt"), []byte("untracked-data\n"), 0o644); err != nil {
			t.Fatalf("write untracked file: %v", err)
		}

		if err := eng.SendInput(ctx, sess.ID, agent.Input{Text: "edit readme"}); err != nil {
			t.Fatalf("SendInput(sess-committed-1): %v", err)
		}
		if got := provider.recordedInputs(sess.ID); len(got) != 1 || got[0].Text != "edit readme" {
			t.Fatalf("recordedInputs(sess-committed-1) = %+v, want [edit readme]", got)
		}

		if err := eng.Stop(ctx, sess.ID); err != nil {
			t.Fatalf("Stop(sess-committed-1): %v", err)
		}

		gotSess, err := eng.Get(ctx, sess.ID)
		if err != nil {
			t.Fatalf("Get(sess-committed-1): %v", err)
		}
		if gotSess.Status != string(agent.StatePausedResumable) {
			t.Fatalf("sess status = %q, want %q", gotSess.Status, agent.StatePausedResumable)
		}

		cp, err := st.LatestCheckpoint(ctx, sess.ID)
		if err != nil {
			t.Fatalf("LatestCheckpoint(sess-committed-1): %v", err)
		}
		if cp.GitHeadSHA == "" {
			t.Fatalf("expected non-empty GitHeadSHA for committed git repo checkpoint")
		}
		if !strings.Contains(cp.DiffPatch, editMarker) {
			t.Fatalf("expected DiffPatch to contain %q, got:\n%s", editMarker, cp.DiffPatch)
		}
		var untracked []vcs.UntrackedFile
		if err := json.Unmarshal([]byte(cp.UntrackedManifestJSON), &untracked); err != nil {
			t.Fatalf("unmarshal UntrackedManifestJSON: %v (raw=%s)", err, cp.UntrackedManifestJSON)
		}
		if len(untracked) != 1 || untracked[0].Path != "scratch.txt" || untracked[0].Content != "untracked-data\n" {
			t.Fatalf("untracked manifest = %+v, want scratch.txt", untracked)
		}
	})
}
