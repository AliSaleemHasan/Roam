package forge

import (
	"context"
	"errors"
	"time"
)

type ForgeType string

const (
	ForgeGitHub    ForgeType = "github"
	ForgeGitLab    ForgeType = "gitlab"
	ForgeBitbucket ForgeType = "bitbucket"
	ForgeGitea     ForgeType = "gitea"
	ForgeForgejo   ForgeType = "forgejo"
)

const DefaultTimeout = 15 * time.Second

var (
	ErrInvalidRemoteURL = errors.New("forge: invalid remote url")
	ErrUnsupportedForge = errors.New("forge: unsupported forge")
	ErrUnauthorized     = errors.New("forge: unauthorized")
	ErrForbidden        = errors.New("forge: forbidden")
	ErrNotFound         = errors.New("forge: not found")
	ErrRateLimited      = errors.New("forge: rate limited")
)

type RemoteInfo struct {
	ForgeType ForgeType
	Host      string
	Owner     string
	Repo      string
}

type ListPRsOptions struct {
	State string
	Page  int
	Size  int
}

type PullRequest struct {
	Number       int
	State        string
	Title        string
	Body         string
	URL          string
	SourceBranch string
	TargetBranch string
	HeadSHA      string
	Author       string
	Draft        bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type FileChange struct {
	Path         string
	PreviousPath string
	SHA          string
	Patch        string
	Added        bool
	Deleted      bool
	Renamed      bool
}

type Comment struct {
	ID        int
	Body      string
	Author    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CheckStatus struct {
	Name        string
	State       string
	Description string
	TargetURL   string
}

type Forge interface {
	ListPRs(ctx context.Context, owner, repo string, opts ListPRsOptions) ([]PullRequest, error)
	GetPR(ctx context.Context, owner, repo string, number int) (PullRequest, error)
	GetPRDiff(ctx context.Context, owner, repo string, number int) ([]FileChange, error)
	CommentPR(ctx context.Context, owner, repo string, number int, body string) (Comment, error)
	ListChecks(ctx context.Context, owner, repo, ref string) ([]CheckStatus, error)
	MergePR(ctx context.Context, owner, repo string, number int) error
}
