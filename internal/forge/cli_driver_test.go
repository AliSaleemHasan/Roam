package forge_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/forge"
)

var _ forge.Forge = (*forge.CLIDriver)(nil)

type recordedCommand struct {
	name string
	args []string
}

type fakeCommandRunner struct {
	calls []recordedCommand
	runFn func(ctx context.Context, name string, args ...string) (forge.CommandResult, error)
}

func (f *fakeCommandRunner) Run(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
	cp := append([]string(nil), args...)
	f.calls = append(f.calls, recordedCommand{name: name, args: cp})
	return f.runFn(ctx, name, cp...)
}

func argsJoined(args []string) string {
	return strings.Join(args, " ")
}

func hasAnyToken(args []string, tokens ...string) bool {
	joined := strings.ToLower(argsJoined(args))
	for _, tok := range tokens {
		if strings.Contains(joined, strings.ToLower(tok)) {
			return true
		}
	}
	return false
}

func TestCLIDriverGitHubNormalizedOutputs(t *testing.T) {
	var (
		gotCommentCall bool
		gotMergeCall   bool
	)

	runner := &fakeCommandRunner{
		runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
			if name != "gh" {
				t.Errorf("command name = %q, want %q", name, "gh")
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("expected context deadline to be set for gh %v", args)
			}

			joined := argsJoined(args)
			switch {
			case hasAnyToken(args, "pr list"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"number": 42,
							"state": "OPEN",
							"title": "Add zero-token CLI driver",
							"body": "Uses local gh auth",
							"url": "https://github.com/octocat/roam/pull/42",
							"headRefName": "feat/cli-driver",
							"baseRefName": "main",
							"headRefOid": "abc1234",
							"author": {"login": "octocat"},
							"isDraft": false,
							"createdAt": "2026-01-10T12:00:00Z",
							"updatedAt": "2026-01-10T13:00:00Z"
						}
					]`),
				}, nil
			case hasAnyToken(args, "pr view"):
				return forge.CommandResult{
					Stdout: []byte(`{
						"number": 42,
						"state": "OPEN",
						"title": "Add zero-token CLI driver",
						"body": "Uses local gh auth",
						"url": "https://github.com/octocat/roam/pull/42",
						"headRefName": "feat/cli-driver",
						"baseRefName": "main",
						"headRefOid": "abc1234",
						"author": {"login": "octocat"},
						"isDraft": false,
						"createdAt": "2026-01-10T12:00:00Z",
						"updatedAt": "2026-01-10T13:00:00Z"
					}`),
				}, nil
			case hasAnyToken(args, "/files", "pr diff"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{"filename": "internal/forge/cli_driver.go", "status": "added", "sha": "111aaa", "patch": "@@ -0,0 +1 @@\n+package forge"},
						{"filename": "internal/forge/old.go", "status": "removed", "sha": "222bbb"},
						{"filename": "internal/forge/resolver.go", "previous_filename": "internal/forge/select.go", "status": "renamed", "sha": "333ccc"}
					]`),
				}, nil
			case hasAnyToken(args, "pr comment", "/comments"):
				if !strings.Contains(joined, "Ship it!") {
					t.Errorf("comment command missing body: %v", args)
				}
				gotCommentCall = true
				return forge.CommandResult{
					Stdout: []byte(`{
						"id": 9001,
						"body": "Ship it!",
						"user": {"login": "reviewer"},
						"created_at": "2026-01-10T14:00:00Z",
						"updated_at": "2026-01-10T14:00:00Z"
					}`),
				}, nil
			case hasAnyToken(args, "/statuses", "checks"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"context": "ci/tests",
							"state": "success",
							"description": "All tests passed",
							"target_url": "https://ci.example.com/builds/1"
						}
					]`),
				}, nil
			case hasAnyToken(args, "pr merge"):
				gotMergeCall = true
				return forge.CommandResult{Stdout: []byte(`{"merged":true}`)}, nil
			default:
				t.Errorf("unexpected gh invocation: %v", args)
				return forge.CommandResult{ExitCode: 1, Stderr: []byte("unexpected command")}, errors.New("exit status 1")
			}
		},
	}

	driver, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeGitHub,
		Runner:    runner,
	})
	if err != nil {
		t.Fatalf("NewCLIDriver(github) error: %v", err)
	}

	ctx := context.Background()

	prs, err := driver.ListPRs(ctx, "octocat", "roam", forge.ListPRsOptions{State: "open", Size: 10})
	if err != nil {
		t.Fatalf("ListPRs() error: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("ListPRs() len = %d, want 1", len(prs))
	}
	if prs[0].Number != 42 || prs[0].State != "open" || prs[0].Title != "Add zero-token CLI driver" ||
		prs[0].SourceBranch != "feat/cli-driver" || prs[0].TargetBranch != "main" ||
		prs[0].HeadSHA != "abc1234" || prs[0].Author != "octocat" {
		t.Errorf("ListPRs()[0] = %+v", prs[0])
	}

	pr, err := driver.GetPR(ctx, "octocat", "roam", 42)
	if err != nil {
		t.Fatalf("GetPR() error: %v", err)
	}
	if pr.Number != 42 || pr.Body != "Uses local gh auth" || pr.URL != "https://github.com/octocat/roam/pull/42" {
		t.Errorf("GetPR() = %+v", pr)
	}

	changes, err := driver.GetPRDiff(ctx, "octocat", "roam", 42)
	if err != nil {
		t.Fatalf("GetPRDiff() error: %v", err)
	}
	if len(changes) != 3 {
		t.Fatalf("GetPRDiff() len = %d, want 3", len(changes))
	}
	if changes[0].Path != "internal/forge/cli_driver.go" || !changes[0].Added || changes[0].Patch == "" {
		t.Errorf("changes[0] = %+v", changes[0])
	}
	if changes[1].Path != "internal/forge/old.go" || !changes[1].Deleted {
		t.Errorf("changes[1] = %+v", changes[1])
	}
	if changes[2].Path != "internal/forge/resolver.go" || changes[2].PreviousPath != "internal/forge/select.go" || !changes[2].Renamed {
		t.Errorf("changes[2] = %+v", changes[2])
	}

	comment, err := driver.CommentPR(ctx, "octocat", "roam", 42, "Ship it!")
	if err != nil {
		t.Fatalf("CommentPR() error: %v", err)
	}
	if !gotCommentCall {
		t.Errorf("CommentPR() did not invoke gh comment command")
	}
	if comment.Body != "Ship it!" {
		t.Errorf("CommentPR() = %+v, want body %q", comment, "Ship it!")
	}

	checks, err := driver.ListChecks(ctx, "octocat", "roam", "abc1234")
	if err != nil {
		t.Fatalf("ListChecks() error: %v", err)
	}
	if len(checks) != 1 {
		t.Fatalf("ListChecks() len = %d, want 1", len(checks))
	}
	if checks[0].Name != "ci/tests" || checks[0].State != "success" ||
		checks[0].Description != "All tests passed" || checks[0].TargetURL != "https://ci.example.com/builds/1" {
		t.Errorf("ListChecks()[0] = %+v", checks[0])
	}

	if err := driver.MergePR(ctx, "octocat", "roam", 42); err != nil {
		t.Fatalf("MergePR() error: %v", err)
	}
	if !gotMergeCall {
		t.Errorf("MergePR() did not invoke gh merge command")
	}
}

func TestCLIDriverGitLabNormalizedOutputs(t *testing.T) {
	var gotMergeCall bool

	runner := &fakeCommandRunner{
		runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
			if name != "glab" {
				t.Errorf("command name = %q, want %q", name, "glab")
			}

			switch {
			case hasAnyToken(args, "mr list"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"iid": 17,
							"state": "opened",
							"title": "Add GitLab CLI driver",
							"description": "Uses local glab auth",
							"web_url": "https://gitlab.com/my-org/roam/-/merge_requests/17",
							"source_branch": "feat/glab",
							"target_branch": "main",
							"sha": "def5678",
							"author": {"username": "marta"},
							"draft": true,
							"created_at": "2026-01-11T09:00:00Z",
							"updated_at": "2026-01-11T10:00:00Z"
						}
					]`),
				}, nil
			case hasAnyToken(args, "mr view"):
				return forge.CommandResult{
					Stdout: []byte(`{
						"iid": 17,
						"state": "opened",
						"title": "Add GitLab CLI driver",
						"description": "Uses local glab auth",
						"web_url": "https://gitlab.com/my-org/roam/-/merge_requests/17",
						"source_branch": "feat/glab",
						"target_branch": "main",
						"sha": "def5678",
						"author": {"username": "marta"},
						"draft": true,
						"created_at": "2026-01-11T09:00:00Z",
						"updated_at": "2026-01-11T10:00:00Z"
					}`),
				}, nil
			case hasAnyToken(args, "/diffs", "/changes", "mr diff"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{"new_path": "internal/forge/glab.go", "old_path": "internal/forge/glab.go", "diff": "@@ -0,0 +1 @@\n+package forge", "new_file": true, "deleted_file": false, "renamed_file": false},
						{"new_path": "internal/forge/renamed.go", "old_path": "internal/forge/orig.go", "diff": "", "new_file": false, "deleted_file": false, "renamed_file": true}
					]`),
				}, nil
			case hasAnyToken(args, "mr note", "/notes"):
				return forge.CommandResult{
					Stdout: []byte(`{
						"id": 501,
						"body": "Looks good",
						"author": {"username": "reviewer"},
						"created_at": "2026-01-11T11:00:00Z",
						"updated_at": "2026-01-11T11:00:00Z"
					}`),
				}, nil
			case hasAnyToken(args, "/statuses"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"name": "gitlab-ci/test",
							"status": "success",
							"description": "Pipeline passed",
							"target_url": "https://gitlab.com/my-org/roam/-/jobs/7"
						}
					]`),
				}, nil
			case hasAnyToken(args, "mr merge"):
				gotMergeCall = true
				return forge.CommandResult{Stdout: []byte(`{"state":"merged"}`)}, nil
			default:
				t.Errorf("unexpected glab invocation: %v", args)
				return forge.CommandResult{ExitCode: 1, Stderr: []byte("unexpected command")}, errors.New("exit status 1")
			}
		},
	}

	driver, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeGitLab,
		Runner:    runner,
	})
	if err != nil {
		t.Fatalf("NewCLIDriver(gitlab) error: %v", err)
	}

	ctx := context.Background()

	prs, err := driver.ListPRs(ctx, "my-org", "roam", forge.ListPRsOptions{State: "open"})
	if err != nil {
		t.Fatalf("ListPRs() error: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("ListPRs() len = %d, want 1", len(prs))
	}
	if prs[0].Number != 17 || prs[0].State != "open" || prs[0].Body != "Uses local glab auth" ||
		prs[0].SourceBranch != "feat/glab" || prs[0].TargetBranch != "main" ||
		prs[0].HeadSHA != "def5678" || prs[0].Author != "marta" || !prs[0].Draft {
		t.Errorf("ListPRs()[0] = %+v", prs[0])
	}

	pr, err := driver.GetPR(ctx, "my-org", "roam", 17)
	if err != nil {
		t.Fatalf("GetPR() error: %v", err)
	}
	if pr.Number != 17 || pr.URL != "https://gitlab.com/my-org/roam/-/merge_requests/17" {
		t.Errorf("GetPR() = %+v", pr)
	}

	changes, err := driver.GetPRDiff(ctx, "my-org", "roam", 17)
	if err != nil {
		t.Fatalf("GetPRDiff() error: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("GetPRDiff() len = %d, want 2", len(changes))
	}
	if changes[0].Path != "internal/forge/glab.go" || !changes[0].Added {
		t.Errorf("changes[0] = %+v", changes[0])
	}
	if changes[1].Path != "internal/forge/renamed.go" || changes[1].PreviousPath != "internal/forge/orig.go" || !changes[1].Renamed {
		t.Errorf("changes[1] = %+v", changes[1])
	}

	comment, err := driver.CommentPR(ctx, "my-org", "roam", 17, "Looks good")
	if err != nil {
		t.Fatalf("CommentPR() error: %v", err)
	}
	if comment.Body != "Looks good" {
		t.Errorf("CommentPR() = %+v, want body %q", comment, "Looks good")
	}

	checks, err := driver.ListChecks(ctx, "my-org", "roam", "def5678")
	if err != nil {
		t.Fatalf("ListChecks() error: %v", err)
	}
	if len(checks) != 1 || checks[0].Name != "gitlab-ci/test" || checks[0].State != "success" {
		t.Errorf("ListChecks() = %+v", checks)
	}

	if err := driver.MergePR(ctx, "my-org", "roam", 17); err != nil {
		t.Fatalf("MergePR() error: %v", err)
	}
	if !gotMergeCall {
		t.Errorf("MergePR() did not invoke glab merge command")
	}
}

func TestCLIDriverTeaNormalizedOutputs(t *testing.T) {
	var gotMergeCall bool

	runner := &fakeCommandRunner{
		runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
			if name != "tea" {
				t.Errorf("command name = %q, want %q", name, "tea")
			}

			switch {
			case hasAnyToken(args, "pulls list"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"index": 7,
							"state": "open",
							"title": "Add tea CLI driver",
							"body": "Uses local tea login",
							"url": "https://codeberg.org/alice/roam/pulls/7",
							"head": {"ref": "feat/tea", "sha": "deadbeef"},
							"base": {"ref": "main"},
							"user": {"login": "alice"},
							"draft": false,
							"created_at": "2026-01-12T08:00:00Z",
							"updated_at": "2026-01-12T08:30:00Z"
						}
					]`),
				}, nil
			case hasAnyToken(args, "pulls merge"):
				gotMergeCall = true
				return forge.CommandResult{Stdout: []byte(`{"merged":true}`)}, nil
			case hasAnyToken(args, "files", "diff"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{"filename": "internal/forge/tea.go", "status": "added", "sha": "444ddd", "patch": "@@ -0,0 +1 @@\n+package forge"}
					]`),
				}, nil
			case hasAnyToken(args, "comment"):
				return forge.CommandResult{
					Stdout: []byte(`{
						"id": 77,
						"body": "Ready to merge",
						"user": {"login": "bob"},
						"created_at": "2026-01-12T09:00:00Z"
					}`),
				}, nil
			case hasAnyToken(args, "status", "checks"):
				return forge.CommandResult{
					Stdout: []byte(`[
						{
							"context": "woodpecker/test",
							"status": "success",
							"description": "Build green",
							"target_url": "https://ci.codeberg.org/12"
						}
					]`),
				}, nil
			case hasAnyToken(args, "pulls"):
				return forge.CommandResult{
					Stdout: []byte(`{
						"index": 7,
						"state": "open",
						"title": "Add tea CLI driver",
						"body": "Uses local tea login",
						"url": "https://codeberg.org/alice/roam/pulls/7",
						"head": {"ref": "feat/tea", "sha": "deadbeef"},
						"base": {"ref": "main"},
						"user": {"login": "alice"},
						"draft": false,
						"created_at": "2026-01-12T08:00:00Z",
						"updated_at": "2026-01-12T08:30:00Z"
					}`),
				}, nil
			default:
				t.Errorf("unexpected tea invocation: %v", args)
				return forge.CommandResult{ExitCode: 1, Stderr: []byte("unexpected command")}, errors.New("exit status 1")
			}
		},
	}

	driver, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeForgejo,
		Runner:    runner,
	})
	if err != nil {
		t.Fatalf("NewCLIDriver(forgejo) error: %v", err)
	}

	ctx := context.Background()

	prs, err := driver.ListPRs(ctx, "alice", "roam", forge.ListPRsOptions{State: "open"})
	if err != nil {
		t.Fatalf("ListPRs() error: %v", err)
	}
	if len(prs) != 1 || prs[0].Number != 7 || prs[0].SourceBranch != "feat/tea" || prs[0].HeadSHA != "deadbeef" || prs[0].Author != "alice" {
		t.Errorf("ListPRs() = %+v", prs)
	}

	pr, err := driver.GetPR(ctx, "alice", "roam", 7)
	if err != nil {
		t.Fatalf("GetPR() error: %v", err)
	}
	if pr.Number != 7 || pr.URL != "https://codeberg.org/alice/roam/pulls/7" {
		t.Errorf("GetPR() = %+v", pr)
	}

	changes, err := driver.GetPRDiff(ctx, "alice", "roam", 7)
	if err != nil {
		t.Fatalf("GetPRDiff() error: %v", err)
	}
	if len(changes) != 1 || changes[0].Path != "internal/forge/tea.go" || !changes[0].Added {
		t.Errorf("GetPRDiff() = %+v", changes)
	}

	comment, err := driver.CommentPR(ctx, "alice", "roam", 7, "Ready to merge")
	if err != nil {
		t.Fatalf("CommentPR() error: %v", err)
	}
	if comment.Body != "Ready to merge" {
		t.Errorf("CommentPR() = %+v, want body %q", comment, "Ready to merge")
	}

	checks, err := driver.ListChecks(ctx, "alice", "roam", "deadbeef")
	if err != nil {
		t.Fatalf("ListChecks() error: %v", err)
	}
	if len(checks) != 1 || checks[0].Name != "woodpecker/test" || checks[0].State != "success" {
		t.Errorf("ListChecks() = %+v", checks)
	}

	if err := driver.MergePR(ctx, "alice", "roam", 7); err != nil {
		t.Fatalf("MergePR() error: %v", err)
	}
	if !gotMergeCall {
		t.Errorf("MergePR() did not invoke tea merge command")
	}
}

func TestCLIDriverSanitizesErrorsAndEnforcesTimeout(t *testing.T) {
	if _, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeBitbucket,
		Runner:    &fakeCommandRunner{},
	}); !errors.Is(err, forge.ErrUnsupportedForge) {
		t.Fatalf("NewCLIDriver(bitbucket) err = %v, want %v", err, forge.ErrUnsupportedForge)
	}

	const leakedGH = "ghp_superSecretToken987654321"
	const leakedGL = "gitlab-token-fixture"

	errRunner := &fakeCommandRunner{
		runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
			return forge.CommandResult{
				ExitCode: 1,
				Stderr:   []byte("HTTP 401: authentication failed with token " + leakedGH + " and Bearer " + leakedGL + "\n"),
			}, errors.New("exit status 1")
		},
	}

	driver, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeGitHub,
		Runner:    errRunner,
	})
	if err != nil {
		t.Fatalf("NewCLIDriver() error: %v", err)
	}

	_, err = driver.GetPR(context.Background(), "octocat", "roam", 99)
	if err == nil {
		t.Fatalf("GetPR() expected error on non-zero exit, got nil")
	}
	if strings.Contains(err.Error(), leakedGH) || strings.Contains(err.Error(), leakedGL) {
		t.Fatalf("GetPR() error leaked secret token: %q", err.Error())
	}
	if !errors.Is(err, forge.ErrUnauthorized) {
		t.Errorf("GetPR() err = %v, want wrapped %v", err, forge.ErrUnauthorized)
	}

	timeoutRunner := &fakeCommandRunner{
		runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
			<-ctx.Done()
			return forge.CommandResult{ExitCode: -1}, ctx.Err()
		},
	}

	slowDriver, err := forge.NewCLIDriver(forge.CLIConfig{
		ForgeType: forge.ForgeGitHub,
		Runner:    timeoutRunner,
		Timeout:   50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewCLIDriver(timeout) error: %v", err)
	}

	start := time.Now()
	_, err = slowDriver.GetPR(context.Background(), "octocat", "roam", 1)
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GetPR() timeout err = %v, want %v", err, context.DeadlineExceeded)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("GetPR() took %v, expected prompt timeout near 50ms", elapsed)
	}
}

func TestForgeResolverPrefersAuthenticatedCLIAndFallsBackToGoSCM(t *testing.T) {
	t.Run("prefers authenticated CLI when no token is configured", func(t *testing.T) {
		runner := &fakeCommandRunner{
			runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
				if name == "gh" {
					return forge.CommandResult{Stdout: []byte("Logged in to github.com as octocat")}, nil
				}
				return forge.CommandResult{ExitCode: 1}, exec.ErrNotFound
			},
		}

		resolver := forge.NewForgeResolver(runner)
		drv, err := resolver.Resolve(context.Background(), forge.ResolveConfig{
			ForgeType: forge.ForgeGitHub,
		})
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		if _, ok := drv.(*forge.CLIDriver); !ok {
			t.Fatalf("Resolve() returned %T, want *forge.CLIDriver", drv)
		}
	})

	t.Run("falls back to GoSCMDriver when CLI binary is absent", func(t *testing.T) {
		runner := &fakeCommandRunner{
			runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
				return forge.CommandResult{ExitCode: -1}, exec.ErrNotFound
			},
		}

		resolver := forge.NewForgeResolver(runner)
		drv, err := resolver.Resolve(context.Background(), forge.ResolveConfig{
			ForgeType: forge.ForgeGitHub,
		})
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		if _, ok := drv.(*forge.GoSCMDriver); !ok {
			t.Fatalf("Resolve() returned %T, want *forge.GoSCMDriver", drv)
		}
	})

	t.Run("falls back to GoSCMDriver when CLI is not authenticated", func(t *testing.T) {
		runner := &fakeCommandRunner{
			runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
				return forge.CommandResult{
					ExitCode: 1,
					Stderr:   []byte("You are not logged into any GitLab hosts"),
				}, errors.New("exit status 1")
			},
		}

		resolver := forge.NewForgeResolver(runner)
		drv, err := resolver.Resolve(context.Background(), forge.ResolveConfig{
			ForgeType: forge.ForgeGitLab,
		})
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		if _, ok := drv.(*forge.GoSCMDriver); !ok {
			t.Fatalf("Resolve() returned %T, want *forge.GoSCMDriver", drv)
		}
	})

	t.Run("uses GoSCMDriver directly when explicit token is configured", func(t *testing.T) {
		runner := &fakeCommandRunner{
			runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
				t.Errorf("CLI probe should not run when explicit token is configured: %s %v", name, args)
				return forge.CommandResult{}, nil
			},
		}

		resolver := forge.NewForgeResolver(runner)
		drv, err := resolver.Resolve(context.Background(), forge.ResolveConfig{
			ForgeType: forge.ForgeGitHub,
			Token:     "ghp_explicitToken123",
		})
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		if _, ok := drv.(*forge.GoSCMDriver); !ok {
			t.Fatalf("Resolve() returned %T, want *forge.GoSCMDriver", drv)
		}
	})

	t.Run("falls back to GoSCMDriver for forges without a CLI driver", func(t *testing.T) {
		runner := &fakeCommandRunner{
			runFn: func(ctx context.Context, name string, args ...string) (forge.CommandResult, error) {
				t.Errorf("unexpected CLI probe for bitbucket: %s %v", name, args)
				return forge.CommandResult{}, nil
			},
		}

		resolver := forge.NewForgeResolver(runner)
		drv, err := resolver.Resolve(context.Background(), forge.ResolveConfig{
			ForgeType: forge.ForgeBitbucket,
		})
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		if _, ok := drv.(*forge.GoSCMDriver); !ok {
			t.Fatalf("Resolve() returned %T, want *forge.GoSCMDriver", drv)
		}
	})
}
