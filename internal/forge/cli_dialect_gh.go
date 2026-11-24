package forge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const ghPRFields = "number,state,title,body,url,headRefName,baseRefName,headRefOid,author,isDraft,createdAt,updatedAt"

type ghDialect struct{}

func (ghDialect) binary() string { return "gh" }

func (ghDialect) authCheckArgs() []string { return []string{"auth", "status"} }

func (ghDialect) listPRsArgs(owner, repo string, opts ListPRsOptions) []string {
	args := []string{"pr", "list", "--repo", owner + "/" + repo, "--json", ghPRFields}
	switch strings.ToLower(strings.TrimSpace(opts.State)) {
	case "", "open":
		args = append(args, "--state", "open")
	case "closed":
		args = append(args, "--state", "closed")
	case "merged":
		args = append(args, "--state", "merged")
	case "all":
		args = append(args, "--state", "all")
	}
	if opts.Size > 0 {
		args = append(args, "--limit", strconv.Itoa(opts.Size))
	}
	return args
}

func (ghDialect) getPRArgs(owner, repo string, number int) []string {
	return []string{"pr", "view", "--repo", owner + "/" + repo, "--json", ghPRFields, "--", strconv.Itoa(number)}
}

func (ghDialect) getPRDiffArgs(owner, repo string, number int) []string {
	endpoint := fmt.Sprintf("repos/%s/%s/pulls/%d/files", url.PathEscape(owner), url.PathEscape(repo), number)
	return []string{"api", endpoint}
}

func (ghDialect) commentPRArgs(owner, repo string, number int, body string) []string {
	endpoint := fmt.Sprintf("repos/%s/%s/issues/%d/comments", url.PathEscape(owner), url.PathEscape(repo), number)
	return []string{"api", "--method", "POST", endpoint, "-f", "body=" + body}
}

func (ghDialect) listChecksArgs(owner, repo, ref string) []string {
	endpoint := fmt.Sprintf("repos/%s/%s/commits/%s/statuses", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref))
	return []string{"api", endpoint}
}

func (ghDialect) mergePRArgs(owner, repo string, number int) []string {
	return []string{"pr", "merge", "--repo", owner + "/" + repo, "--", strconv.Itoa(number)}
}

type ghPRPayload struct {
	Number      int       `json:"number"`
	State       string    `json:"state"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	URL         string    `json:"url"`
	HeadRefName string    `json:"headRefName"`
	BaseRefName string    `json:"baseRefName"`
	HeadRefOid  string    `json:"headRefOid"`
	IsDraft     bool      `json:"isDraft"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
}

func (p ghPRPayload) toPullRequest() PullRequest {
	return PullRequest{
		Number:       p.Number,
		State:        normalizePRState(p.State),
		Title:        p.Title,
		Body:         p.Body,
		URL:          p.URL,
		SourceBranch: p.HeadRefName,
		TargetBranch: p.BaseRefName,
		HeadSHA:      p.HeadRefOid,
		Author:       p.Author.Login,
		Draft:        p.IsDraft,
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
	}
}

func (ghDialect) parsePRList(data []byte) ([]PullRequest, error) {
	var raw []ghPRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse gh pr list: %w", err)
	}
	out := make([]PullRequest, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.toPullRequest())
	}
	return out, nil
}

func (ghDialect) parsePR(data []byte) (PullRequest, error) {
	var raw ghPRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return PullRequest{}, fmt.Errorf("forge: parse gh pr: %w", err)
	}
	return raw.toPullRequest(), nil
}

func (ghDialect) parseDiff(data []byte) ([]FileChange, error) {
	return parseGitHubStyleDiff("gh", data)
}

func (ghDialect) parseComment(data []byte) (Comment, error) {
	return parseGitHubStyleComment("gh", data)
}

func (ghDialect) parseChecks(data []byte) ([]CheckStatus, error) {
	var raw []struct {
		Context     string `json:"context"`
		State       string `json:"state"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse gh checks: %w", err)
	}
	out := make([]CheckStatus, 0, len(raw))
	for _, item := range raw {
		out = append(out, CheckStatus{
			Name:        item.Context,
			State:       strings.ToLower(item.State),
			Description: item.Description,
			TargetURL:   item.TargetURL,
		})
	}
	return out, nil
}

func parseGitHubStyleDiff(bin string, data []byte) ([]FileChange, error) {
	var raw []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		SHA              string `json:"sha"`
		Patch            string `json:"patch"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse %s diff: %w", bin, err)
	}
	out := make([]FileChange, 0, len(raw))
	for _, item := range raw {
		status := strings.ToLower(item.Status)
		out = append(out, FileChange{
			Path:         item.Filename,
			PreviousPath: item.PreviousFilename,
			SHA:          item.SHA,
			Patch:        item.Patch,
			Added:        status == "added",
			Deleted:      status == "removed" || status == "deleted",
			Renamed:      status == "renamed",
		})
	}
	return out, nil
}

func parseGitHubStyleComment(bin string, data []byte) (Comment, error) {
	var raw struct {
		ID        int       `json:"id"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Comment{}, fmt.Errorf("forge: parse %s comment: %w", bin, err)
	}
	return Comment{
		ID:        raw.ID,
		Body:      raw.Body,
		Author:    raw.User.Login,
		CreatedAt: raw.CreatedAt,
		UpdatedAt: raw.UpdatedAt,
	}, nil
}
