package mcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/forge"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Roam Test",
		"GIT_AUTHOR_EMAIL=test@roam.local",
		"GIT_COMMITTER_NAME=Roam Test",
		"GIT_COMMITTER_EMAIL=test@roam.local",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func setupTempGitRepoWithRemote(t *testing.T) (repoDir, bareDir, branch string) {
	t.Helper()
	bareDir = filepath.Join(t.TempDir(), "remote.git")
	if err := os.MkdirAll(bareDir, 0o755); err != nil {
		t.Fatalf("mkdir bare: %v", err)
	}
	runGit(t, bareDir, "init", "--bare")

	repoDir = filepath.Join(t.TempDir(), "worktree")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit(t, repoDir, "init")
	runGit(t, repoDir, "remote", "add", "origin", bareDir)

	helloPath := filepath.Join(repoDir, "hello.txt")
	if err := os.WriteFile(helloPath, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatalf("write hello.txt: %v", err)
	}
	runGit(t, repoDir, "add", "hello.txt")
	runGit(t, repoDir, "commit", "-m", "initial commit")

	branch = runGit(t, repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	runGit(t, repoDir, "push", "-u", "origin", branch)
	return repoDir, bareDir, branch
}

func TestRegisterVCSTools_RegistersAllSevenWithValidSchemas(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	err := RegisterVCSTools(reg, VCSToolsConfig{
		Driver:  vcs.NewGitDriver(),
		WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("RegisterVCSTools failed: %v", err)
	}

	expected := []string{
		"vcs.commit",
		"vcs.diff_file",
		"vcs.diff_stat",
		"vcs.push",
		"vcs.read_blob",
		"vcs.revert",
		"vcs.status",
	}
	schemas := reg.ListSchemas()
	if len(schemas) != len(expected) {
		t.Fatalf("expected %d vcs tools, got %d", len(expected), len(schemas))
	}
	for i, name := range expected {
		if schemas[i].Name != name {
			t.Errorf("schema[%d]: expected %q, got %q", i, name, schemas[i].Name)
		}
		if schemas[i].Description == "" {
			t.Errorf("schema %q has empty description", name)
		}
		var obj map[string]any
		if err := json.Unmarshal(schemas[i].InputSchema, &obj); err != nil {
			t.Errorf("schema %q has invalid inputSchema JSON: %v", name, err)
		}
		if obj["type"] != "object" {
			t.Errorf("schema %q inputSchema.type = %v, want object", name, obj["type"])
		}
	}
}

func TestVCSTools_RealGitWorktree(t *testing.T) {
	repoDir, bareDir, branch := setupTempGitRepoWithRemote(t)
	reg := NewToolRegistry(10 * time.Second)
	if err := RegisterVCSTools(reg, VCSToolsConfig{
		Driver:  vcs.NewGitDriver(),
		WorkDir: repoDir,
	}); err != nil {
		t.Fatalf("RegisterVCSTools: %v", err)
	}

	ctx := context.Background()
	helloPath := filepath.Join(repoDir, "hello.txt")
	if err := os.WriteFile(helloPath, []byte("line1\nline2\nline3\n"), 0o644); err != nil {
		t.Fatalf("modify hello.txt: %v", err)
	}

	// 1. vcs.status
	statusRaw, err := reg.Invoke(ctx, "vcs.status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("vcs.status: %v", err)
	}
	var status vcs.StatusResult
	if err := json.Unmarshal(statusRaw, &status); err != nil {
		t.Fatalf("unmarshal vcs.status: %v", err)
	}
	if status.Branch != branch {
		t.Errorf("vcs.status branch = %q, want %q", status.Branch, branch)
	}
	if len(status.Files) != 1 || status.Files[0].Path != "hello.txt" {
		t.Errorf("vcs.status files = %+v, want [hello.txt]", status.Files)
	}

	// 2. vcs.diff_stat
	diffStatRaw, err := reg.Invoke(ctx, "vcs.diff_stat", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("vcs.diff_stat: %v", err)
	}
	var stats []vcs.FileDiffStat
	if err := json.Unmarshal(diffStatRaw, &stats); err != nil {
		t.Fatalf("unmarshal vcs.diff_stat: %v", err)
	}
	if len(stats) != 1 || stats[0].Path != "hello.txt" || stats[0].Additions != 1 {
		t.Errorf("vcs.diff_stat = %+v, want hello.txt +1", stats)
	}

	// 3. vcs.diff_file
	diffFileRaw, err := reg.Invoke(ctx, "vcs.diff_file", json.RawMessage(`{"path":"hello.txt"}`))
	if err != nil {
		t.Fatalf("vcs.diff_file: %v", err)
	}
	var fileDiff vcs.FileDiff
	if err := json.Unmarshal(diffFileRaw, &fileDiff); err != nil {
		t.Fatalf("unmarshal vcs.diff_file: %v", err)
	}
	if fileDiff.Path != "hello.txt" || !strings.Contains(fileDiff.Hunk, "+line3") {
		t.Errorf("vcs.diff_file unexpected result: %+v", fileDiff)
	}

	// 4. vcs.read_blob
	blobRaw, err := reg.Invoke(ctx, "vcs.read_blob", json.RawMessage(`{"rev":"HEAD","path":"hello.txt"}`))
	if err != nil {
		t.Fatalf("vcs.read_blob: %v", err)
	}
	var blob ReadBlobOutput
	if err := json.Unmarshal(blobRaw, &blob); err != nil {
		t.Fatalf("unmarshal vcs.read_blob: %v", err)
	}
	if blob.Path != "hello.txt" || blob.Content != "line1\nline2\n" {
		t.Errorf("vcs.read_blob = %+v, want original HEAD content", blob)
	}

	// 5. vcs.revert
	revertRaw, err := reg.Invoke(ctx, "vcs.revert", json.RawMessage(`{"paths":["hello.txt"]}`))
	if err != nil {
		t.Fatalf("vcs.revert: %v", err)
	}
	var reverted RevertOutput
	if err := json.Unmarshal(revertRaw, &reverted); err != nil {
		t.Fatalf("unmarshal vcs.revert: %v", err)
	}
	if !reverted.OK {
		t.Errorf("vcs.revert OK = false, want true")
	}
	afterRevert, err := os.ReadFile(helloPath)
	if err != nil {
		t.Fatalf("read hello.txt after revert: %v", err)
	}
	if string(afterRevert) != "line1\nline2\n" {
		t.Errorf("hello.txt not reverted: %q", string(afterRevert))
	}

	// 6. vcs.commit
	if err := os.WriteFile(helloPath, []byte("line1\nline2\ncommitted\n"), 0o644); err != nil {
		t.Fatalf("modify hello.txt for commit: %v", err)
	}
	commitRaw, err := reg.Invoke(ctx, "vcs.commit", json.RawMessage(`{"message":"add committed line","paths":["hello.txt"]}`))
	if err != nil {
		t.Fatalf("vcs.commit: %v", err)
	}
	var committed CommitOutput
	if err := json.Unmarshal(commitRaw, &committed); err != nil {
		t.Fatalf("unmarshal vcs.commit: %v", err)
	}
	headSHA := runGit(t, repoDir, "rev-parse", "HEAD")
	if committed.SHA != headSHA || committed.SHA == "" {
		t.Errorf("vcs.commit SHA = %q, want %q", committed.SHA, headSHA)
	}

	// 7. vcs.push
	pushArgs, _ := json.Marshal(map[string]string{"remote": "origin", "branch": branch})
	pushRaw, err := reg.Invoke(ctx, "vcs.push", pushArgs)
	if err != nil {
		t.Fatalf("vcs.push: %v", err)
	}
	var pushed PushOutput
	if err := json.Unmarshal(pushRaw, &pushed); err != nil {
		t.Fatalf("unmarshal vcs.push: %v", err)
	}
	if !pushed.OK {
		t.Errorf("vcs.push OK = false, want true")
	}
	remoteSHA := runGit(t, bareDir, "rev-parse", "refs/heads/"+branch)
	if remoteSHA != headSHA {
		t.Errorf("bare remote HEAD = %q, want %q", remoteSHA, headSHA)
	}
}

type mockForge struct {
	lastOwner   string
	lastRepo    string
	lastPRNum   int
	lastBody    string
	lastRef     string
	lastListOpt forge.ListPRsOptions
	merged      bool
}

func (m *mockForge) ListPRs(ctx context.Context, owner, repo string, opts forge.ListPRsOptions) ([]forge.PullRequest, error) {
	m.lastOwner, m.lastRepo, m.lastListOpt = owner, repo, opts
	return []forge.PullRequest{
		{Number: 42, State: "open", Title: "Add MCP tools", Author: "alice"},
	}, nil
}

func (m *mockForge) GetPR(ctx context.Context, owner, repo string, number int) (forge.PullRequest, error) {
	m.lastOwner, m.lastRepo, m.lastPRNum = owner, repo, number
	return forge.PullRequest{Number: number, State: "open", Title: "Add MCP tools", HeadSHA: "abc123"}, nil
}

func (m *mockForge) GetPRDiff(ctx context.Context, owner, repo string, number int) ([]forge.FileChange, error) {
	m.lastOwner, m.lastRepo, m.lastPRNum = owner, repo, number
	return []forge.FileChange{{Path: "internal/mcp/registry.go", Added: true, Patch: "+package mcp"}}, nil
}

func (m *mockForge) CommentPR(ctx context.Context, owner, repo string, number int, body string) (forge.Comment, error) {
	m.lastOwner, m.lastRepo, m.lastPRNum, m.lastBody = owner, repo, number, body
	return forge.Comment{ID: 7, Body: body, Author: "roam-bot"}, nil
}

func (m *mockForge) ListChecks(ctx context.Context, owner, repo, ref string) ([]forge.CheckStatus, error) {
	m.lastOwner, m.lastRepo, m.lastRef = owner, repo, ref
	return []forge.CheckStatus{{Name: "go-test", State: "success"}}, nil
}

func (m *mockForge) MergePR(ctx context.Context, owner, repo string, number int) error {
	m.lastOwner, m.lastRepo, m.lastPRNum = owner, repo, number
	m.merged = true
	return nil
}

func TestRegisterForgeTools_RegistersAllSixWithValidSchemas(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	err := RegisterForgeTools(reg, ForgeToolsConfig{
		Driver: &mockForge{},
		Owner:  "acme",
		Repo:   "roam",
	})
	if err != nil {
		t.Fatalf("RegisterForgeTools failed: %v", err)
	}

	expected := []string{
		"forge.comment_pr",
		"forge.get_pr",
		"forge.get_pr_diff",
		"forge.list_checks",
		"forge.list_prs",
		"forge.merge_pr",
	}
	schemas := reg.ListSchemas()
	if len(schemas) != len(expected) {
		t.Fatalf("expected %d forge tools, got %d", len(expected), len(schemas))
	}
	for i, name := range expected {
		if schemas[i].Name != name {
			t.Errorf("schema[%d]: expected %q, got %q", i, name, schemas[i].Name)
		}
		if schemas[i].Description == "" {
			t.Errorf("schema %q has empty description", name)
		}
		var obj map[string]any
		if err := json.Unmarshal(schemas[i].InputSchema, &obj); err != nil {
			t.Errorf("schema %q has invalid inputSchema JSON: %v", name, err)
		}
		if obj["type"] != "object" {
			t.Errorf("schema %q inputSchema.type = %v, want object", name, obj["type"])
		}
	}
}

func TestForgeTools_ScopedToRepo(t *testing.T) {
	mf := &mockForge{}
	reg := NewToolRegistry(5 * time.Second)
	if err := RegisterForgeTools(reg, ForgeToolsConfig{
		Driver: mf,
		Owner:  "acme",
		Repo:   "roam",
	}); err != nil {
		t.Fatalf("RegisterForgeTools: %v", err)
	}

	ctx := context.Background()

	// 1. forge.list_prs
	raw, err := reg.Invoke(ctx, "forge.list_prs", json.RawMessage(`{"state":"open","page":1,"size":10}`))
	if err != nil {
		t.Fatalf("forge.list_prs: %v", err)
	}
	var prs []forge.PullRequest
	if err := json.Unmarshal(raw, &prs); err != nil {
		t.Fatalf("unmarshal forge.list_prs: %v", err)
	}
	if len(prs) != 1 || prs[0].Number != 42 || mf.lastOwner != "acme" || mf.lastRepo != "roam" {
		t.Errorf("forge.list_prs unexpected: prs=%+v owner=%q repo=%q", prs, mf.lastOwner, mf.lastRepo)
	}

	// 2. forge.get_pr
	raw, err = reg.Invoke(ctx, "forge.get_pr", json.RawMessage(`{"number":42}`))
	if err != nil {
		t.Fatalf("forge.get_pr: %v", err)
	}
	var pr forge.PullRequest
	if err := json.Unmarshal(raw, &pr); err != nil {
		t.Fatalf("unmarshal forge.get_pr: %v", err)
	}
	if pr.Number != 42 || pr.HeadSHA != "abc123" || mf.lastOwner != "acme" || mf.lastRepo != "roam" {
		t.Errorf("forge.get_pr unexpected: pr=%+v", pr)
	}

	// 3. forge.get_pr_diff
	raw, err = reg.Invoke(ctx, "forge.get_pr_diff", json.RawMessage(`{"number":42}`))
	if err != nil {
		t.Fatalf("forge.get_pr_diff: %v", err)
	}
	var changes []forge.FileChange
	if err := json.Unmarshal(raw, &changes); err != nil {
		t.Fatalf("unmarshal forge.get_pr_diff: %v", err)
	}
	if len(changes) != 1 || changes[0].Path != "internal/mcp/registry.go" {
		t.Errorf("forge.get_pr_diff unexpected: %+v", changes)
	}

	// 4. forge.comment_pr
	raw, err = reg.Invoke(ctx, "forge.comment_pr", json.RawMessage(`{"number":42,"body":"LGTM"}`))
	if err != nil {
		t.Fatalf("forge.comment_pr: %v", err)
	}
	var comment forge.Comment
	if err := json.Unmarshal(raw, &comment); err != nil {
		t.Fatalf("unmarshal forge.comment_pr: %v", err)
	}
	if comment.ID != 7 || comment.Body != "LGTM" || mf.lastBody != "LGTM" {
		t.Errorf("forge.comment_pr unexpected: %+v", comment)
	}

	// 5. forge.list_checks
	raw, err = reg.Invoke(ctx, "forge.list_checks", json.RawMessage(`{"ref":"abc123"}`))
	if err != nil {
		t.Fatalf("forge.list_checks: %v", err)
	}
	var checks []forge.CheckStatus
	if err := json.Unmarshal(raw, &checks); err != nil {
		t.Fatalf("unmarshal forge.list_checks: %v", err)
	}
	if len(checks) != 1 || checks[0].Name != "go-test" || mf.lastRef != "abc123" {
		t.Errorf("forge.list_checks unexpected: %+v", checks)
	}

	// 6. forge.merge_pr
	raw, err = reg.Invoke(ctx, "forge.merge_pr", json.RawMessage(`{"number":42}`))
	if err != nil {
		t.Fatalf("forge.merge_pr: %v", err)
	}
	var merged MergePROutput
	if err := json.Unmarshal(raw, &merged); err != nil {
		t.Fatalf("unmarshal forge.merge_pr: %v", err)
	}
	if !merged.Merged || merged.Number != 42 || !mf.merged {
		t.Errorf("forge.merge_pr unexpected: out=%+v merged=%v", merged, mf.merged)
	}
}
