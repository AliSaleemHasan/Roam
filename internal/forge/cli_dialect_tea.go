package forge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type teaDialect struct{}

func (teaDialect) binary() string { return "tea" }

func (teaDialect) authCheckArgs() []string { return []string{"logins", "list"} }

func (teaDialect) listPRsArgs(owner, repo string, opts ListPRsOptions) []string {
	args := []string{"pulls", "list", "--repo", owner + "/" + repo, "--output", "json"}
	switch strings.ToLower(strings.TrimSpace(opts.State)) {
	case "", "open":
		args = append(args, "--state", "open")
	case "closed":
		args = append(args, "--state", "closed")
	case "all":
		args = append(args, "--state", "all")
	}
	if opts.Size > 0 {
		args = append(args, "--limit", strconv.Itoa(opts.Size))
	}
	if opts.Page > 0 {
		args = append(args, "--page", strconv.Itoa(opts.Page))
	}
	return args
}

func (teaDialect) getPRArgs(owner, repo string, number int) []string {
	return []string{"pulls", "--repo", owner + "/" + repo, "--output", "json", "--", strconv.Itoa(number)}
}

func (teaDialect) getPRDiffArgs(owner, repo string, number int) []string {
	endpoint := fmt.Sprintf("repos/%s/%s/pulls/%d/files", url.PathEscape(owner), url.PathEscape(repo), number)
	return []string{"api", endpoint}
}

func (teaDialect) commentPRArgs(owner, repo string, number int, body string) []string {
	return []string{"comment", "--repo", owner + "/" + repo, "--output", "json", "--", strconv.Itoa(number), body}
}

func (teaDialect) listChecksArgs(owner, repo, ref string) []string {
	endpoint := fmt.Sprintf("repos/%s/%s/commits/%s/statuses", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref))
	return []string{"api", endpoint}
}

func (teaDialect) mergePRArgs(owner, repo string, number int) []string {
	return []string{"pulls", "merge", "--repo", owner + "/" + repo, "--", strconv.Itoa(number)}
}

type teaPRPayload struct {
	Index     int       `json:"index"`
	State     string    `json:"state"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	URL       string    `json:"url"`
	Draft     bool      `json:"draft"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Head      struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (p teaPRPayload) toPullRequest() PullRequest {
	return PullRequest{
		Number:       p.Index,
		State:        normalizePRState(p.State),
		Title:        p.Title,
		Body:         p.Body,
		URL:          p.URL,
		SourceBranch: p.Head.Ref,
		TargetBranch: p.Base.Ref,
		HeadSHA:      p.Head.SHA,
		Author:       p.User.Login,
		Draft:        p.Draft,
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
	}
}

func (teaDialect) parsePRList(data []byte) ([]PullRequest, error) {
	var raw []teaPRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse tea pulls list: %w", err)
	}
	out := make([]PullRequest, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.toPullRequest())
	}
	return out, nil
}

func (teaDialect) parsePR(data []byte) (PullRequest, error) {
	var raw teaPRPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return PullRequest{}, fmt.Errorf("forge: parse tea pull: %w", err)
	}
	return raw.toPullRequest(), nil
}

func (teaDialect) parseDiff(data []byte) ([]FileChange, error) {
	return parseGitHubStyleDiff("tea", data)
}

func (teaDialect) parseComment(data []byte) (Comment, error) {
	return parseGitHubStyleComment("tea", data)
}

func (teaDialect) parseChecks(data []byte) ([]CheckStatus, error) {
	var raw []struct {
		Context     string `json:"context"`
		Status      string `json:"status"`
		State       string `json:"state"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("forge: parse tea checks: %w", err)
	}
	out := make([]CheckStatus, 0, len(raw))
	for _, item := range raw {
		state := item.Status
		if state == "" {
			state = item.State
		}
		out = append(out, CheckStatus{
			Name:        item.Context,
			State:       strings.ToLower(state),
			Description: item.Description,
			TargetURL:   item.TargetURL,
		})
	}
	return out, nil
}
