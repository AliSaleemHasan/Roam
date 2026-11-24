package forge_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/forge"
)

var _ forge.Forge = (*forge.GoSCMDriver)(nil)

func TestParseRemoteURL(t *testing.T) {
	tests := []struct {
		name      string
		rawURL    string
		want      forge.RemoteInfo
		wantErrIs error
	}{
		{
			name:   "github https with .git",
			rawURL: "https://github.com/octocat/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitHub,
				Host:      "github.com",
				Owner:     "octocat",
				Repo:      "roam",
			},
		},
		{
			name:   "github https without .git",
			rawURL: "https://github.com/octocat/roam",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitHub,
				Host:      "github.com",
				Owner:     "octocat",
				Repo:      "roam",
			},
		},
		{
			name:   "github scp ssh",
			rawURL: "git@github.com:octocat/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitHub,
				Host:      "github.com",
				Owner:     "octocat",
				Repo:      "roam",
			},
		},
		{
			name:   "github ssh scheme",
			rawURL: "ssh://git@github.com/octocat/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitHub,
				Host:      "github.com",
				Owner:     "octocat",
				Repo:      "roam",
			},
		},
		{
			name:   "gitlab https",
			rawURL: "https://gitlab.com/my-org/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitLab,
				Host:      "gitlab.com",
				Owner:     "my-org",
				Repo:      "roam",
			},
		},
		{
			name:   "gitlab ssh nested subgroup",
			rawURL: "git@gitlab.com:my-org/platform/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitLab,
				Host:      "gitlab.com",
				Owner:     "my-org/platform",
				Repo:      "roam",
			},
		},
		{
			name:   "bitbucket https",
			rawURL: "https://bitbucket.org/team/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeBitbucket,
				Host:      "bitbucket.org",
				Owner:     "team",
				Repo:      "roam",
			},
		},
		{
			name:   "bitbucket ssh",
			rawURL: "git@bitbucket.org:team/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeBitbucket,
				Host:      "bitbucket.org",
				Owner:     "team",
				Repo:      "roam",
			},
		},
		{
			name:   "custom gitea https",
			rawURL: "https://gitea.example.com/alice/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeGitea,
				Host:      "gitea.example.com",
				Owner:     "alice",
				Repo:      "roam",
			},
		},
		{
			name:   "custom forgejo ssh",
			rawURL: "git@forgejo.example.com:alice/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeForgejo,
				Host:      "forgejo.example.com",
				Owner:     "alice",
				Repo:      "roam",
			},
		},
		{
			name:   "codeberg forgejo https",
			rawURL: "https://codeberg.org/alice/roam.git",
			want: forge.RemoteInfo{
				ForgeType: forge.ForgeForgejo,
				Host:      "codeberg.org",
				Owner:     "alice",
				Repo:      "roam",
			},
		},
		{
			name:      "empty remote url",
			rawURL:    "",
			wantErrIs: forge.ErrInvalidRemoteURL,
		},
		{
			name:      "missing repo segment",
			rawURL:    "https://github.com/octocat",
			wantErrIs: forge.ErrInvalidRemoteURL,
		},
		{
			name:      "malformed remote url",
			rawURL:    "not-a-remote-url",
			wantErrIs: forge.ErrInvalidRemoteURL,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := forge.ParseRemoteURL(tc.rawURL)
			if tc.wantErrIs != nil {
				if !errors.Is(err, tc.wantErrIs) {
					t.Fatalf("ParseRemoteURL(%q) err = %v, want %v", tc.rawURL, err, tc.wantErrIs)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRemoteURL(%q) unexpected error: %v", tc.rawURL, err)
			}
			if got != tc.want {
				t.Errorf("ParseRemoteURL(%q) = %+v, want %+v", tc.rawURL, got, tc.want)
			}
		})
	}
}

func TestGoSCMDriverSixForgeMethods(t *testing.T) {
	const testToken = "ghp_testfixturetoken123456"

	var (
		gotCommentBody string
		mergedPR       bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); !strings.Contains(auth, testToken) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"missing token"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octocat/roam/pulls":
			_, _ = w.Write([]byte(`[
				{
					"number": 42,
					"state": "open",
					"title": "Add forge adapter",
					"body": "Implements drone/go-scm driver",
					"html_url": "https://github.com/octocat/roam/pull/42",
					"draft": false,
					"user": {"login": "octocat"},
					"head": {"ref": "feat/forge", "sha": "abc1234"},
					"base": {"ref": "main"},
					"created_at": "2026-01-10T12:00:00Z",
					"updated_at": "2026-01-10T13:00:00Z"
				}
			]`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octocat/roam/pulls/42":
			_, _ = w.Write([]byte(`{
				"number": 42,
				"state": "open",
				"title": "Add forge adapter",
				"body": "Implements drone/go-scm driver",
				"html_url": "https://github.com/octocat/roam/pull/42",
				"draft": false,
				"user": {"login": "octocat"},
				"head": {"ref": "feat/forge", "sha": "abc1234"},
				"base": {"ref": "main"},
				"created_at": "2026-01-10T12:00:00Z",
				"updated_at": "2026-01-10T13:00:00Z"
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octocat/roam/pulls/42/files":
			_, _ = w.Write([]byte(`[
				{"filename": "internal/forge/forge.go", "status": "added", "sha": "111aaa"},
				{"filename": "internal/forge/legacy.go", "status": "removed", "sha": "222bbb"},
				{"filename": "internal/forge/goscm.go", "status": "renamed", "previous_filename": "internal/forge/scm.go", "sha": "333ccc"}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octocat/roam/issues/42/comments":
			var payload struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotCommentBody = payload.Body
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id": 9001,
				"body": "Ship it!",
				"user": {"login": "reviewer"},
				"created_at": "2026-01-10T14:00:00Z"
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octocat/roam/commits/abc1234/statuses":
			_, _ = w.Write([]byte(`[
				{
					"state": "success",
					"context": "ci/tests",
					"description": "All tests passed",
					"target_url": "https://ci.example.com/builds/1"
				}
			]`))
		case r.Method == http.MethodPut && r.URL.Path == "/repos/octocat/roam/pulls/42/merge":
			mergedPR = true
			_, _ = w.Write([]byte(`{"sha":"merged123","merged":true,"message":"Pull Request successfully merged"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	driver, err := forge.NewGoSCMDriver(forge.GoSCMConfig{
		ForgeType: forge.ForgeGitHub,
		BaseURL:   srv.URL,
		Token:     testToken,
	})
	if err != nil {
		t.Fatalf("NewGoSCMDriver() error: %v", err)
	}

	ctx := context.Background()

	prs, err := driver.ListPRs(ctx, "octocat", "roam", forge.ListPRsOptions{State: "open", Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("ListPRs() error: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("ListPRs() len = %d, want 1", len(prs))
	}
	if prs[0].Number != 42 || prs[0].Title != "Add forge adapter" || prs[0].SourceBranch != "feat/forge" || prs[0].TargetBranch != "main" || prs[0].HeadSHA != "abc1234" || prs[0].Author != "octocat" {
		t.Errorf("ListPRs()[0] = %+v", prs[0])
	}

	pr, err := driver.GetPR(ctx, "octocat", "roam", 42)
	if err != nil {
		t.Fatalf("GetPR() error: %v", err)
	}
	if pr.Number != 42 || pr.Body != "Implements drone/go-scm driver" || pr.URL != "https://github.com/octocat/roam/pull/42" {
		t.Errorf("GetPR() = %+v", pr)
	}

	changes, err := driver.GetPRDiff(ctx, "octocat", "roam", 42)
	if err != nil {
		t.Fatalf("GetPRDiff() error: %v", err)
	}
	if len(changes) != 3 {
		t.Fatalf("GetPRDiff() len = %d, want 3", len(changes))
	}
	if changes[0].Path != "internal/forge/forge.go" || !changes[0].Added {
		t.Errorf("changes[0] = %+v, want added internal/forge/forge.go", changes[0])
	}
	if changes[1].Path != "internal/forge/legacy.go" || !changes[1].Deleted {
		t.Errorf("changes[1] = %+v, want deleted internal/forge/legacy.go", changes[1])
	}
	if changes[2].Path != "internal/forge/goscm.go" || !changes[2].Renamed {
		t.Errorf("changes[2] = %+v, want renamed internal/forge/goscm.go", changes[2])
	}

	comment, err := driver.CommentPR(ctx, "octocat", "roam", 42, "Ship it!")
	if err != nil {
		t.Fatalf("CommentPR() error: %v", err)
	}
	if gotCommentBody != "Ship it!" {
		t.Errorf("posted comment body = %q, want %q", gotCommentBody, "Ship it!")
	}
	if comment.ID != 9001 || comment.Body != "Ship it!" || comment.Author != "reviewer" {
		t.Errorf("CommentPR() = %+v", comment)
	}

	checks, err := driver.ListChecks(ctx, "octocat", "roam", "abc1234")
	if err != nil {
		t.Fatalf("ListChecks() error: %v", err)
	}
	if len(checks) != 1 {
		t.Fatalf("ListChecks() len = %d, want 1", len(checks))
	}
	if checks[0].Name != "ci/tests" || checks[0].State != "success" || checks[0].Description != "All tests passed" || checks[0].TargetURL != "https://ci.example.com/builds/1" {
		t.Errorf("ListChecks()[0] = %+v", checks[0])
	}

	if err := driver.MergePR(ctx, "octocat", "roam", 42); err != nil {
		t.Fatalf("MergePR() error: %v", err)
	}
	if !mergedPR {
		t.Errorf("MergePR() did not issue merge request")
	}
}

func TestGoSCMDriverNormalizesUpstreamHTTPErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantErr    error
	}{
		{name: "401 unauthorized", statusCode: http.StatusUnauthorized, wantErr: forge.ErrUnauthorized},
		{name: "403 forbidden", statusCode: http.StatusForbidden, wantErr: forge.ErrForbidden},
		{name: "404 not found", statusCode: http.StatusNotFound, wantErr: forge.ErrNotFound},
		{name: "429 rate limited", statusCode: http.StatusTooManyRequests, wantErr: forge.ErrRateLimited},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(`{"message":"upstream failure"}`))
			}))
			defer srv.Close()

			driver, err := forge.NewGoSCMDriver(forge.GoSCMConfig{
				ForgeType: forge.ForgeGitHub,
				BaseURL:   srv.URL,
				Token:     "ghp_test",
			})
			if err != nil {
				t.Fatalf("NewGoSCMDriver() error: %v", err)
			}

			_, err = driver.GetPR(context.Background(), "octocat", "roam", 99)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("GetPR() err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestGoSCMDriverSupportsAllForgesAndTimeout(t *testing.T) {
	if forge.DefaultTimeout != 15*time.Second {
		t.Fatalf("DefaultTimeout = %v, want 15s", forge.DefaultTimeout)
	}

	for _, ft := range []forge.ForgeType{
		forge.ForgeGitHub,
		forge.ForgeGitLab,
		forge.ForgeBitbucket,
		forge.ForgeGitea,
		forge.ForgeForgejo,
	} {
		driver, err := forge.NewGoSCMDriver(forge.GoSCMConfig{
			ForgeType: ft,
			BaseURL:   "https://forge.example.com",
			Token:     "tok_test",
		})
		if err != nil {
			t.Fatalf("NewGoSCMDriver(%q) unexpected error: %v", ft, err)
		}
		if driver == nil {
			t.Fatalf("NewGoSCMDriver(%q) returned nil driver", ft)
		}
	}

	if _, err := forge.NewGoSCMDriver(forge.GoSCMConfig{
		ForgeType: forge.ForgeType("unknown-forge"),
		BaseURL:   "https://forge.example.com",
	}); !errors.Is(err, forge.ErrUnsupportedForge) {
		t.Fatalf("NewGoSCMDriver(unknown) err = %v, want %v", err, forge.ErrUnsupportedForge)
	}

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	driver, err := forge.NewGoSCMDriver(forge.GoSCMConfig{
		ForgeType: forge.ForgeGitHub,
		BaseURL:   srv.URL,
		Token:     "ghp_test",
		Timeout:   50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewGoSCMDriver() error: %v", err)
	}

	start := time.Now()
	_, err = driver.GetPR(context.Background(), "octocat", "roam", 1)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("GetPR() expected timeout error, got nil")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("GetPR() took %v, expected prompt timeout near 50ms", elapsed)
	}
}
