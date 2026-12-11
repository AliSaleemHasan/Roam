package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/runner"
)

var version = "0.1.0-dev"

const (
	schemaVersion          = "1"
	eventResultType        = "event.result"
	defaultDiscoverTimeout = 6 * time.Second
	defaultRunTimeout      = 10 * time.Minute
)

type errorDocument struct {
	SchemaVersion string `json:"schema_version"`
	Error         string `json:"error"`
}

type runDocument struct {
	SchemaVersion string `json:"schema_version"`
	Status        string `json:"status"`
	Agent         string `json:"agent"`
	Model         string `json:"model"`
	Output        string `json:"output"`
	ErrorKind     string `json:"error_kind,omitempty"`
	Error         string `json:"error,omitempty"`
	DurationMS    int64  `json:"duration_ms"`
}

type streamResult struct {
	Type string `json:"type"`
	runDocument
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(args) == 0 || isHelpFlag(args[0]) {
		printUsage(stdout)
		return 0
	}
	if isVersionArg(args[0]) {
		fmt.Fprintf(stdout, "roam-runner %s\n", version)
		return 0
	}
	switch args[0] {
	case "discover":
		return runDiscover(ctx, args[1:], stdout, stderr)
	case "run":
		return runAgent(ctx, args[1:], stdin, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "roam-runner: unknown command %q\n", args[0])
		return 2
	}
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

func isVersionArg(arg string) bool {
	return arg == "--version" || arg == "-version" || arg == "version"
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: roam-runner <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  discover   List configured and discovered agents and providers")
	fmt.Fprintln(w, "  run        Run one prompt against an agent or provider")
	fmt.Fprintln(w, "  version    Print the roam-runner version")
}

func runDiscover(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("discover", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config-dir", "", "configuration directory")
	timeout := fs.Duration("timeout", defaultDiscoverTimeout, "discovery timeout")
	fs.Bool("json", false, "write one JSON object to stdout")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam-runner discover [--config-dir dir] [--timeout 6s] [--json]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "roam-runner: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	dir, err := resolveConfigDir(*configDir)
	if err != nil {
		return writeDiscoverFailure(stdout, stderr, err)
	}
	callCtx, cancel := discoverContext(ctx, *timeout)
	defer cancel()
	resp, err := runner.Discover(callCtx, runner.DiscoverOptions{ConfigDir: dir})
	if err != nil {
		return writeDiscoverFailure(stdout, stderr, err)
	}
	if resp.SchemaVersion == "" {
		resp.SchemaVersion = schemaVersion
	}
	if resp.Agents == nil {
		resp.Agents = []runner.AgentView{}
	}
	if resp.Providers == nil {
		resp.Providers = []runner.ProviderView{}
	}
	if err := writeJSON(stdout, resp); err != nil {
		fmt.Fprintf(stderr, "roam-runner: write result: %v\n", err)
		return 1
	}
	return 0
}

func discoverContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return context.WithCancel(ctx)
}

func writeDiscoverFailure(stdout, stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "roam-runner: %s\n", err)
	doc := errorDocument{SchemaVersion: schemaVersion, Error: err.Error()}
	if werr := writeJSON(stdout, doc); werr != nil {
		fmt.Fprintf(stderr, "roam-runner: write result: %v\n", werr)
	}
	return 1
}

func runAgent(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	agentID := fs.String("agent", "", "agent or provider id")
	modelID := fs.String("model", "", "model id")
	configDir := fs.String("config-dir", "", "configuration directory")
	workdir := fs.String("workdir", "", "workspace directory")
	timeout := fs.Duration("timeout", defaultRunTimeout, "run timeout")
	promptFlag := fs.String("prompt", "", "prompt text")
	promptFile := fs.String("prompt-file", "", "file containing the prompt")
	permission := fs.String("permission-mode", string(runner.PermissionModeDeny), "permission mode: deny or allow")
	stream := fs.Bool("stream", false, "write NDJSON events to stdout")
	jsonOut := fs.Bool("json", false, "write one JSON object to stdout")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam-runner run --agent id [--model id] [--workdir dir] [--config-dir dir] [--prompt text | --prompt-file path] [--timeout 10m] [--permission-mode deny|allow] [--stream] [--json]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "roam-runner: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *stream && *jsonOut {
		fmt.Fprintln(stderr, "roam-runner: pass only one of --stream or --json")
		return 2
	}
	if strings.TrimSpace(*agentID) == "" {
		fmt.Fprintln(stderr, "roam-runner: --agent is required")
		return 2
	}
	mode, err := parsePermission(*permission)
	if err != nil {
		fmt.Fprintf(stderr, "roam-runner: %s\n", err)
		return 2
	}
	sawPrompt, sawFile := false, false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "prompt":
			sawPrompt = true
		case "prompt-file":
			sawFile = true
		}
	})
	prompt, err := loadPrompt(ctx, stdin, *promptFlag, sawPrompt, *promptFile, sawFile)
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return writeContextResult(stdout, stderr, *agentID, *modelID, err)
		}
		fmt.Fprintf(stderr, "roam-runner: %s\n", err)
		return 2
	}
	if prompt == "" {
		fmt.Fprintln(stderr, "roam-runner: missing prompt (use --prompt, --prompt-file, or stdin)")
		return 2
	}
	dir, err := resolveConfigDir(*configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam-runner: %s\n", err)
		doc := runDocument{
			SchemaVersion: schemaVersion,
			Status:        "failed",
			Agent:         *agentID,
			Model:         *modelID,
			Error:         err.Error(),
		}
		_ = writeJSON(stdout, doc)
		return 1
	}

	req := runner.RunRequest{
		ConfigDir:      dir,
		AgentID:        *agentID,
		ModelID:        *modelID,
		WorkDir:        *workdir,
		Prompt:         prompt,
		Timeout:        *timeout,
		PermissionMode: mode,
	}
	var eventErr error
	var onEvent func(agent.AgentEvent)
	if *stream {
		onEvent = func(ev agent.AgentEvent) {
			if eventErr != nil {
				return
			}
			eventErr = writeJSON(stdout, ev)
		}
	}
	started := time.Now()
	resp, err := runner.Run(ctx, req, onEvent)
	doc, code := runOutcome(req, resp, err, time.Since(started))
	if code == 2 {
		msg := "unknown agent or model"
		if err != nil {
			msg = err.Error()
		}
		fmt.Fprintf(stderr, "roam-runner: %s\n", msg)
		return 2
	}
	if *stream {
		if eventErr != nil {
			fmt.Fprintf(stderr, "roam-runner: write event: %v\n", eventErr)
			return 1
		}
		if werr := writeJSON(stdout, streamResult{Type: eventResultType, runDocument: doc}); werr != nil {
			fmt.Fprintf(stderr, "roam-runner: write result: %v\n", werr)
			return 1
		}
	} else if werr := writeJSON(stdout, doc); werr != nil {
		fmt.Fprintf(stderr, "roam-runner: write result: %v\n", werr)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "roam-runner: %s\n", err)
	}
	return code
}

func loadPrompt(ctx context.Context, stdin io.Reader, prompt string, promptSet bool, promptFile string, fileSet bool) (string, error) {
	if promptSet && fileSet {
		return "", errors.New("pass only one of --prompt or --prompt-file")
	}
	if fileSet {
		body, err := readFileContext(ctx, promptFile)
		if err != nil {
			if ctx != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return "", err
			}
			return "", fmt.Errorf("read prompt file: %w", err)
		}
		return string(body), nil
	}
	if promptSet {
		return prompt, nil
	}
	if stdin == nil {
		return "", nil
	}
	body, err := readAllContext(ctx, stdin)
	if err != nil {
		if ctx != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return "", err
		}
		return "", fmt.Errorf("read prompt from stdin: %w", err)
	}
	return string(body), nil
}

// readAllContext returns when ctx ends. signal.NotifyContext consumes SIGINT
// and SIGTERM, so a blocking read would ignore them until the read returned.
func readAllContext(ctx context.Context, r io.Reader) ([]byte, error) {
	if ctx == nil {
		return io.ReadAll(r)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type readResult struct {
		body []byte
		err  error
	}
	ready := make(chan readResult, 1)
	go func() {
		body, err := io.ReadAll(r)
		ready <- readResult{body, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ready:
		return res.body, res.err
	}
}

func readFileContext(ctx context.Context, path string) ([]byte, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readAllContext(ctx, f)
}

func writeContextResult(stdout, stderr io.Writer, agentID, modelID string, err error) int {
	doc, code := runOutcome(runner.RunRequest{AgentID: agentID, ModelID: modelID}, runner.RunResponse{}, err, 0)
	if werr := writeJSON(stdout, doc); werr != nil {
		fmt.Fprintf(stderr, "roam-runner: write result: %v\n", werr)
		return 1
	}
	fmt.Fprintf(stderr, "roam-runner: %s\n", err)
	return code
}

func parsePermission(raw string) (runner.PermissionMode, error) {
	switch runner.PermissionMode(raw) {
	case runner.PermissionModeDeny:
		return runner.PermissionModeDeny, nil
	case runner.PermissionModeAllow:
		return runner.PermissionModeAllow, nil
	default:
		return "", fmt.Errorf("invalid --permission-mode %q (want deny or allow)", raw)
	}
}

func resolveConfigDir(explicit string) (string, error) {
	dir := strings.TrimSpace(explicit)
	if dir != "" {
		return dir, nil
	}
	return config.DefaultDir()
}

func runOutcome(req runner.RunRequest, resp runner.RunResponse, err error, elapsed time.Duration) (runDocument, int) {
	doc := runDocument{
		SchemaVersion: resp.SchemaVersion,
		Status:        resp.Status,
		Agent:         resp.Agent,
		Model:         resp.Model,
		Output:        resp.Output,
		DurationMS:    elapsed.Milliseconds(),
	}
	if doc.SchemaVersion == "" {
		doc.SchemaVersion = schemaVersion
	}
	if doc.Agent == "" {
		doc.Agent = req.AgentID
	}
	if doc.Model == "" {
		doc.Model = req.ModelID
	}
	if err == nil {
		switch doc.Status {
		case "":
			doc.Status = "completed"
			return doc, 0
		case "timeout":
			return doc, 124
		case "failed":
			return doc, 1
		default:
			return doc, 0
		}
	}
	if errors.Is(err, runner.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) || doc.Status == "timeout" {
		doc.Status = "timeout"
		return doc, 124
	}
	if errors.Is(err, runner.ErrUnknownAgent) || errors.Is(err, runner.ErrUnknownModel) {
		return doc, 2
	}
	doc.Status = "failed"
	doc.Error = err.Error()
	var agentErr *agent.AgentError
	if errors.As(err, &agentErr) && agentErr != nil && agentErr.Kind != "" {
		doc.ErrorKind = string(agentErr.Kind)
	}
	return doc, 1
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
