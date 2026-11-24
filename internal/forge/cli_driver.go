package forge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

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
