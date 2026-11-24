package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/drone/go-scm/scm"
	"github.com/drone/go-scm/scm/driver/bitbucket"
	"github.com/drone/go-scm/scm/driver/gitea"
	"github.com/drone/go-scm/scm/driver/github"
	"github.com/drone/go-scm/scm/driver/gitlab"
	"github.com/drone/go-scm/scm/transport"
)

type GoSCMConfig struct {
	ForgeType ForgeType
	BaseURL   string
	Token     string
	Timeout   time.Duration
}

type GoSCMDriver struct {
	forgeType ForgeType
	client    *scm.Client
}

func NewGoSCMDriver(cfg GoSCMConfig) (*GoSCMDriver, error) {
	client, err := newSCMClient(cfg.ForgeType, cfg.BaseURL)
	if err != nil {
		return nil, err
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	var baseTransport http.RoundTripper = http.DefaultTransport
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		baseTransport = dt.Clone()
	}
	if cfg.Token != "" {
		baseTransport = &transport.BearerToken{
			Token: cfg.Token,
			Base:  baseTransport,
		}
	}

	client.Client = &http.Client{
		Timeout:   timeout,
		Transport: baseTransport,
	}

	return &GoSCMDriver{
		forgeType: cfg.ForgeType,
		client:    client,
	}, nil
}

func newSCMClient(forgeType ForgeType, baseURL string) (*scm.Client, error) {
	switch forgeType {
	case ForgeGitHub:
		if baseURL == "" {
			return github.NewDefault(), nil
		}
		return github.New(baseURL)
	case ForgeGitLab:
		if baseURL == "" {
			return gitlab.NewDefault(), nil
		}
		return gitlab.New(baseURL)
	case ForgeBitbucket:
		if baseURL == "" {
			return bitbucket.NewDefault(), nil
		}
		return bitbucket.New(baseURL)
	case ForgeGitea:
		return gitea.New(baseURL)
	case ForgeForgejo:
		if baseURL == "" {
			baseURL = "https://codeberg.org"
		}
		return gitea.New(baseURL)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedForge, forgeType)
	}
}

func (d *GoSCMDriver) ListPRs(ctx context.Context, owner, repo string, opts ListPRsOptions) ([]PullRequest, error) {
	scmOpts := scm.PullRequestListOptions{
		Page: opts.Page,
		Size: opts.Size,
	}
	switch strings.ToLower(opts.State) {
	case "", "open":
		scmOpts.Open = true
	case "closed":
		scmOpts.Closed = true
	case "all":
		scmOpts.Open = true
		scmOpts.Closed = true
	}

	prs, res, err := d.client.PullRequests.List(ctx, scm.Join(owner, repo), scmOpts)
	if err != nil {
		return nil, normalizeError(res, err)
	}

	out := make([]PullRequest, 0, len(prs))
	for _, pr := range prs {
		if pr == nil {
			continue
		}
		out = append(out, convertPullRequest(pr))
	}
	return out, nil
}

func (d *GoSCMDriver) GetPR(ctx context.Context, owner, repo string, number int) (PullRequest, error) {
	pr, res, err := d.client.PullRequests.Find(ctx, scm.Join(owner, repo), number)
	if err != nil {
		return PullRequest{}, normalizeError(res, err)
	}
	if pr == nil {
		return PullRequest{}, ErrNotFound
	}
	return convertPullRequest(pr), nil
}

func (d *GoSCMDriver) GetPRDiff(ctx context.Context, owner, repo string, number int) ([]FileChange, error) {
	changes, res, err := d.client.PullRequests.ListChanges(ctx, scm.Join(owner, repo), number, scm.ListOptions{})
	if err != nil {
		return nil, normalizeError(res, err)
	}

	out := make([]FileChange, 0, len(changes))
	for _, c := range changes {
		if c == nil {
			continue
		}
		out = append(out, FileChange{
			Path:         c.Path,
			PreviousPath: c.PrevFilePath,
			SHA:          c.Sha,
			Patch:        c.Patch,
			Added:        c.Added,
			Deleted:      c.Deleted,
			Renamed:      c.Renamed,
		})
	}
	return out, nil
}

func (d *GoSCMDriver) CommentPR(ctx context.Context, owner, repo string, number int, body string) (Comment, error) {
	comment, res, err := d.client.PullRequests.CreateComment(ctx, scm.Join(owner, repo), number, &scm.CommentInput{
		Body: body,
	})
	if err != nil {
		return Comment{}, normalizeError(res, err)
	}
	if comment == nil {
		return Comment{}, nil
	}
	return Comment{
		ID:        comment.ID,
		Body:      comment.Body,
		Author:    comment.Author.Login,
		CreatedAt: comment.Created,
		UpdatedAt: comment.Updated,
	}, nil
}

func (d *GoSCMDriver) ListChecks(ctx context.Context, owner, repo, ref string) ([]CheckStatus, error) {
	if d.forgeType == ForgeGitHub {
		return d.listGitHubChecks(ctx, owner, repo, ref)
	}

	statuses, res, err := d.client.Repositories.ListStatus(ctx, scm.Join(owner, repo), ref, scm.ListOptions{})
	if err != nil {
		return nil, normalizeError(res, err)
	}

	out := make([]CheckStatus, 0, len(statuses))
	for _, s := range statuses {
		if s == nil {
			continue
		}
		out = append(out, CheckStatus{
			Name:        s.Label,
			State:       convertState(s.State),
			Description: s.Desc,
			TargetURL:   s.Target,
		})
	}
	return out, nil
}

func (d *GoSCMDriver) listGitHubChecks(ctx context.Context, owner, repo, ref string) ([]CheckStatus, error) {
	req := &scm.Request{
		Method: http.MethodGet,
		Path: fmt.Sprintf(
			"repos/%s/%s/commits/%s/statuses",
			url.PathEscape(owner),
			url.PathEscape(repo),
			url.PathEscape(ref),
		),
	}
	res, err := d.client.Do(ctx, req)
	if err != nil {
		return nil, normalizeError(res, err)
	}
	defer res.Body.Close()

	if res.Status >= http.StatusMultipleChoices {
		return nil, normalizeError(res, fmt.Errorf("forge: upstream status %d", res.Status))
	}

	var raw []struct {
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return nil, err
	}

	out := make([]CheckStatus, 0, len(raw))
	for _, item := range raw {
		out = append(out, CheckStatus{
			Name:        item.Context,
			State:       item.State,
			Description: item.Description,
			TargetURL:   item.TargetURL,
		})
	}
	return out, nil
}

func (d *GoSCMDriver) MergePR(ctx context.Context, owner, repo string, number int) error {
	res, err := d.client.PullRequests.Merge(ctx, scm.Join(owner, repo), number)
	if err != nil {
		return normalizeError(res, err)
	}
	return nil
}

func convertPullRequest(pr *scm.PullRequest) PullRequest {
	state := "open"
	switch {
	case pr.Merged:
		state = "merged"
	case pr.Closed:
		state = "closed"
	}

	headSHA := pr.Sha
	if headSHA == "" {
		headSHA = pr.Head.Sha
	}

	return PullRequest{
		Number:       pr.Number,
		State:        state,
		Title:        pr.Title,
		Body:         pr.Body,
		URL:          pr.Link,
		SourceBranch: pr.Source,
		TargetBranch: pr.Target,
		HeadSHA:      headSHA,
		Author:       pr.Author.Login,
		Draft:        pr.Draft,
		CreatedAt:    pr.Created,
		UpdatedAt:    pr.Updated,
	}
}

func convertState(state scm.State) string {
	switch state {
	case scm.StatePending:
		return "pending"
	case scm.StateRunning:
		return "running"
	case scm.StateSuccess:
		return "success"
	case scm.StateFailure:
		return "failure"
	case scm.StateCanceled:
		return "canceled"
	case scm.StateError:
		return "error"
	default:
		return "unknown"
	}
}

func normalizeError(res *scm.Response, err error) error {
	if err == nil {
		return nil
	}
	if res != nil {
		switch res.Status {
		case http.StatusUnauthorized:
			return fmt.Errorf("%w: %v", ErrUnauthorized, err)
		case http.StatusForbidden:
			return fmt.Errorf("%w: %v", ErrForbidden, err)
		case http.StatusNotFound:
			return fmt.Errorf("%w: %v", ErrNotFound, err)
		case http.StatusTooManyRequests:
			return fmt.Errorf("%w: %v", ErrRateLimited, err)
		}
	}
	switch {
	case errors.Is(err, scm.ErrNotFound):
		return fmt.Errorf("%w: %v", ErrNotFound, err)
	case errors.Is(err, scm.ErrNotAuthorized):
		return fmt.Errorf("%w: %v", ErrUnauthorized, err)
	default:
		return err
	}
}
