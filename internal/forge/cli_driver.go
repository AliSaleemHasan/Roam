package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxCLIErrorLength = 256

const ghPRFields = "number,state,title,body,url,headRefName,baseRefName,headRefOid,author,isDraft,createdAt,updatedAt"

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]+|github_pat_[A-Za-z0-9_]+)\b`),
	regexp.MustCompile(`\b(?:glpat|gldt|gloas|glrt)-[A-Za-z0-9_\-]+\b`),
	regexp.MustCompile(`(?i)\b(bearer|token|basic)\s+[A-Za-z0-9._\-+/=]+\b`),
	regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:TOKEN|SECRET|PASSWORD|PASSWD|API_KEY|AUTH)[A-Z0-9_]*)\s*=\s*\S+`),
	regexp.MustCompile(`(?i)\b(token|password|passwd|secret|api[_-]?key|authorization)\s*[:=]\s*\S+`),
	regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`),
}

type CommandResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (CommandResult, error)
}

type execCommandRunner struct{}

func (execCommandRunner) Run(ctx context.Context, name string, args ...string) (CommandResult, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := CommandResult{
		Stdout: stdout.Bytes(),
		Stderr: stderr.Bytes(),
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		return res, err
	}
	return res, nil
}

type CLIConfig struct {
	ForgeType ForgeType
	Runner    CommandRunner
	Timeout   time.Duration
}

type CLIDriver struct {
	forgeType ForgeType
	dialect   cliDialect
	runner    CommandRunner
	timeout   time.Duration
}

type cliDialect interface {
	binary() string
	authCheckArgs() []string
	listPRsArgs(owner, repo string, opts ListPRsOptions) []string
	getPRArgs(owner, repo string, number int) []string
	getPRDiffArgs(owner, repo string, number int) []string
	commentPRArgs(owner, repo string, number int, body string) []string
	listChecksArgs(owner, repo, ref string) []string
	mergePRArgs(owner, repo string, number int) []string
	parsePRList(data []byte) ([]PullRequest, error)
	parsePR(data []byte) (PullRequest, error)
	parseDiff(data []byte) ([]FileChange, error)
	parseComment(data []byte) (Comment, error)
	parseChecks(data []byte) ([]CheckStatus, error)
}

func dialectForForge(ft ForgeType) (cliDialect, bool) {
	switch ft {
	case ForgeGitHub:
		return ghDialect{}, true
	case ForgeGitLab:
		return glabDialect{}, true
	case ForgeGitea, ForgeForgejo:
		return teaDialect{}, true
	default:
		return nil, false
	}
}

func NewCLIDriver(cfg CLIConfig) (*CLIDriver, error) {
	dialect, ok := dialectForForge(cfg.ForgeType)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedForge, cfg.ForgeType)
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	runner := cfg.Runner
	if runner == nil {
		runner = execCommandRunner{}
	}

	return &CLIDriver{
		forgeType: cfg.ForgeType,
		dialect:   dialect,
		runner:    runner,
		timeout:   timeout,
	}, nil
}

func (d *CLIDriver) ListPRs(ctx context.Context, owner, repo string, opts ListPRsOptions) ([]PullRequest, error) {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return nil, err
	}
	out, err := d.exec(ctx, d.dialect.listPRsArgs(owner, repo, opts))
	if err != nil {
		return nil, err
	}
	return d.dialect.parsePRList(out)
}

func (d *CLIDriver) GetPR(ctx context.Context, owner, repo string, number int) (PullRequest, error) {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return PullRequest{}, err
	}
	if err := validatePRNumber(number); err != nil {
		return PullRequest{}, err
	}
	out, err := d.exec(ctx, d.dialect.getPRArgs(owner, repo, number))
	if err != nil {
		return PullRequest{}, err
	}
	return d.dialect.parsePR(out)
}

func (d *CLIDriver) GetPRDiff(ctx context.Context, owner, repo string, number int) ([]FileChange, error) {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return nil, err
	}
	if err := validatePRNumber(number); err != nil {
		return nil, err
	}
	out, err := d.exec(ctx, d.dialect.getPRDiffArgs(owner, repo, number))
	if err != nil {
		return nil, err
	}
	return d.dialect.parseDiff(out)
}

func (d *CLIDriver) CommentPR(ctx context.Context, owner, repo string, number int, body string) (Comment, error) {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return Comment{}, err
	}
	if err := validatePRNumber(number); err != nil {
		return Comment{}, err
	}
	out, err := d.exec(ctx, d.dialect.commentPRArgs(owner, repo, number, body))
	if err != nil {
		return Comment{}, err
	}
	return d.dialect.parseComment(out)
}

func (d *CLIDriver) ListChecks(ctx context.Context, owner, repo, ref string) ([]CheckStatus, error) {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return nil, err
	}
	if err := validateRef(ref); err != nil {
		return nil, err
	}
	out, err := d.exec(ctx, d.dialect.listChecksArgs(owner, repo, ref))
	if err != nil {
		return nil, err
	}
	return d.dialect.parseChecks(out)
}

func (d *CLIDriver) MergePR(ctx context.Context, owner, repo string, number int) error {
	if err := validateOwnerRepo(owner, repo); err != nil {
		return err
	}
	if err := validatePRNumber(number); err != nil {
		return err
	}
	_, err := d.exec(ctx, d.dialect.mergePRArgs(owner, repo, number))
	return err
}

func (d *CLIDriver) exec(ctx context.Context, args []string) ([]byte, error) {
	runCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()

	res, err := d.runner.Run(runCtx, d.dialect.binary(), args...)
	if err != nil || res.ExitCode != 0 {
		return nil, classifyCLIError(runCtx, d.dialect.binary(), res, err)
	}
	return res.Stdout, nil
}

func validateOwnerRepo(owner, repo string) error {
	if owner == "" || repo == "" {
		return errors.New("forge: owner and repo are required")
	}
	if err := validatePathSegments(owner, true); err != nil {
		return fmt.Errorf("forge: invalid owner: %w", err)
	}
	if err := validatePathSegments(repo, false); err != nil {
		return fmt.Errorf("forge: invalid repo: %w", err)
	}
	return nil
}

func validatePathSegments(value string, allowSlash bool) error {
	if strings.HasPrefix(value, "-") {
		return errors.New("value must not start with '-'")
	}
	if hasControlOrSpace(value) {
		return errors.New("value must not contain whitespace or control characters")
	}
	if !allowSlash && strings.Contains(value, "/") {
		return errors.New("value must not contain '/'")
	}
	for _, seg := range strings.Split(value, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, "-") {
			return errors.New("invalid path segment")
		}
	}
	return nil
}

func validatePRNumber(number int) error {
	if number <= 0 {
		return fmt.Errorf("forge: invalid pull request number %d", number)
	}
	return nil
}

func validateRef(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") || hasControlOrSpace(ref) || strings.Contains(ref, "..") {
		return errors.New("forge: invalid git ref")
	}
	return nil
}

func hasControlOrSpace(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func classifyCLIError(ctx context.Context, bin string, res CommandResult, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("forge: %s command timed out: %w", bin, context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("forge: %s command canceled: %w", bin, context.Canceled)
	}

	raw := strings.TrimSpace(string(res.Stderr))
	if raw == "" && err != nil {
		raw = err.Error()
	}
	sanitized := sanitizeCLIError(raw)
	sentinel := matchCLISentinel(raw)
	if sentinel != nil {
		return fmt.Errorf("%w: %s failed (exit %d): %s", sentinel, bin, res.ExitCode, sanitized)
	}
	return fmt.Errorf("forge: %s failed (exit %d): %s", bin, res.ExitCode, sanitized)
}

func matchCLISentinel(stderr string) error {
	lower := strings.ToLower(stderr)
	switch {
	case strings.Contains(lower, "401") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "authentication failed") ||
		strings.Contains(lower, "not logged in"):
		return ErrUnauthorized
	case strings.Contains(lower, "403") || strings.Contains(lower, "forbidden"):
		return ErrForbidden
	case strings.Contains(lower, "404") || strings.Contains(lower, "not found"):
		return ErrNotFound
	case strings.Contains(lower, "429") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "too many requests"):
		return ErrRateLimited
	default:
		return nil
	}
}

func sanitizeCLIError(raw string) string {
	redacted := raw
	for _, pat := range secretPatterns {
		redacted = pat.ReplaceAllStringFunc(redacted, func(match string) string {
			if strings.HasPrefix(match, "://") {
				return "://[REDACTED]@"
			}
			return "[REDACTED]"
		})
	}

	var b strings.Builder
	b.Grow(len(redacted))
	prevSpace := false
	for _, r := range redacted {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}

	clean := strings.TrimSpace(b.String())
	if runes := []rune(clean); len(runes) > maxCLIErrorLength {
		clean = string(runes[:maxCLIErrorLength-3]) + "..."
	}
	if clean == "" {
		return "command failed"
	}
	return clean
}

func normalizePRState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "opened", "open":
		return "open"
	case "closed":
		return "closed"
	case "merged":
		return "merged"
	default:
		return strings.ToLower(strings.TrimSpace(state))
	}
}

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
