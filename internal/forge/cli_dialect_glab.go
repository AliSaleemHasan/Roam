package forge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type glabDialect struct{}

func (glabDialect) binary() string { return "glab" }

func (glabDialect) authCheckArgs() []string { return []string{"auth", "status"} }

func (glabDialect) listPRsArgs(owner, repo string, opts ListPRsOptions) []string {
	args := []string{"mr", "list", "--repo", owner + "/" + repo, "--output", "json"}
	switch strings.ToLower(strings.TrimSpace(opts.State)) {
	case "closed":
		args = append(args, "--closed")
	case "merged":
		args = append(args, "--merged")
	case "all":
		args = append(args, "--all")
	}
	if opts.Size > 0 {
		args = append(args, "--per-page", strconv.Itoa(opts.Size))
	}
	if opts.Page > 0 {
		args = append(args, "--page", strconv.Itoa(opts.Page))
	}
	return args
}

func (glabDialect) getPRArgs(owner, repo string, number int) []string {
	return []string{"mr", "view", "--repo", owner + "/" + repo, "--output", "json", "--", strconv.Itoa(number)}
}

func (glabDialect) getPRDiffArgs(owner, repo string, number int) []string {
	project := url.PathEscape(owner + "/" + repo)
	endpoint := fmt.Sprintf("projects/%s/merge_requests/%d/diffs", project, number)
	return []string{"api", endpoint}
}

func (glabDialect) commentPRArgs(owner, repo string, number int, body string) []string {
	project := url.PathEscape(owner + "/" + repo)
	endpoint := fmt.Sprintf("projects/%s/merge_requests/%d/notes", project, number)
	return []string{"api", "--method", "POST", endpoint, "-f", "body=" + body}
}

func (glabDialect) listChecksArgs(owner, repo, ref string) []string {
	project := url.PathEscape(owner + "/" + repo)
	endpoint := fmt.Sprintf("projects/%s/repository/commits/%s/statuses", project, url.PathEscape(ref))
	return []string{"api", endpoint}
}

func (glabDialect) mergePRArgs(owner, repo string, number int) []string {
	return []string{"mr", "merge", "--repo", owner + "/" + repo, "--yes", "--", strconv.Itoa(number)}
}

type glabMRPayload struct {
	IID          int       `json:"iid"`
	State        string    `json:"state"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	WebURL       string    `json:"web_url"`
	SourceBranch string    `json:"source_branch"`
	TargetBranch string    `json:"target_branch"`
	SHA          string    `json:"sha"`
	Draft        bool      `json:"draft"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Author       struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (p glabMRPayload) toPullRequest() PullRequest {
	return PullRequest{
		Number:       p.IID,
		State:        normalizePRState(p.State),
		Title:        p.Title,
		Body:         p.Description,
		URL:          p.WebURL,
		SourceBranch: p.SourceBranch,
		TargetBranch: p.TargetBranch,
		HeadSHA:      p.SHA,
		Author:       p.Author.Username,
		Draft:        p.Draft,
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
	}
}

func (glabDialect) parsePRList(data []byte) ([]PullRequest, error) {
	var raw []glabMRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse glab mr list: %w", err)
	}
	out := make([]PullRequest, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.toPullRequest())
	}
	return out, nil
}

func (glabDialect) parsePR(data []byte) (PullRequest, error) {
	var raw glabMRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return PullRequest{}, fmt.Errorf("forge: parse glab mr: %w", err)
	}
	return raw.toPullRequest(), nil
}

func (glabDialect) parseDiff(data []byte) ([]FileChange, error) {
	var raw []struct {
		NewPath     string `json:"new_path"`
		OldPath     string `json:"old_path"`
		Diff        string `json:"diff"`
		NewFile     bool   `json:"new_file"`
		DeletedFile bool   `json:"deleted_file"`
		RenamedFile bool   `json:"renamed_file"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse glab diff: %w", err)
	}
	out := make([]FileChange, 0, len(raw))
	for _, item := range raw {
		path := item.NewPath
		if path == "" {
			path = item.OldPath
		}
		prevPath := ""
		if item.RenamedFile {
			prevPath = item.OldPath
		}
		out = append(out, FileChange{
			Path:         path,
			PreviousPath: prevPath,
			Patch:        item.Diff,
			Added:        item.NewFile,
			Deleted:      item.DeletedFile,
			Renamed:      item.RenamedFile,
		})
	}
	return out, nil
}

func (glabDialect) parseComment(data []byte) (Comment, error) {
	var raw struct {
		ID        int       `json:"id"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Author    struct {
			Username string `json:"username"`
		} `json:"author"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Comment{}, fmt.Errorf("forge: parse glab comment: %w", err)
	}
	return Comment{
		ID:        raw.ID,
		Body:      raw.Body,
		Author:    raw.Author.Username,
		CreatedAt: raw.CreatedAt,
		UpdatedAt: raw.UpdatedAt,
	}, nil
}

func (glabDialect) parseChecks(data []byte) ([]CheckStatus, error) {
	var raw []struct {
		Name        string `json:"name"`
		Status      string `json:"status"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse glab checks: %w", err)
	}
	out := make([]CheckStatus, 0, len(raw))
	for _, item := range raw {
		out = append(out, CheckStatus{
			Name:        item.Name,
			State:       strings.ToLower(item.Status),
			Description: item.Description,
			TargetURL:   item.TargetURL,
		})
	}
	return out, nil
}
