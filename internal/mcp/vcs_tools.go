package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func RegisterVCSTools(reg *ToolRegistry, cfg VCSToolsConfig) error {
	if reg == nil {
		return errors.New("mcp: nil tool registry")
	}
	if cfg.Driver == nil {
		return errors.New("mcp: vcs driver must not be nil")
	}
	workDir := strings.TrimSpace(cfg.WorkDir)
	if workDir == "" {
		return errors.New("mcp: vcs worktree directory must not be empty")
	}

	driver := cfg.Driver
	timeout := cfg.Timeout

	defs := []ToolDefinition{
		{
			Name:        "vcs.status",
			Description: "Return the current branch and working tree file statuses for the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, _ json.RawMessage) (any, error) {
				res, err := driver.Status(ctx, workDir)
				if err != nil {
					return nil, wrapVCSError(err)
				}
				return res, nil
			},
		},
		{
			Name:        "vcs.diff_stat",
			Description: "Return per-file diff addition and deletion counts for the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, _ json.RawMessage) (any, error) {
				stats, err := driver.DiffStat(ctx, workDir)
				if err != nil {
					return nil, wrapVCSError(err)
				}
				if stats == nil {
					stats = []vcs.FileDiffStat{}
				}
				return stats, nil
			},
		},
		{
			Name:        "vcs.diff_file",
			Description: "Return the unified diff hunk for a single repository-relative file path.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Repository-relative file path"},"max_bytes":{"type":"integer","description":"Maximum bytes to return"}},"required":["path"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Path     string `json:"path"`
					MaxBytes int    `json:"max_bytes"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Path) == "" {
					return nil, fmt.Errorf("%w: path must not be empty", ErrInvalidArguments)
				}
				if in.MaxBytes < 0 {
					return nil, fmt.Errorf("%w: max_bytes must be non-negative", ErrInvalidArguments)
				}
				diff, err := driver.DiffFile(ctx, workDir, in.Path, in.MaxBytes)
				if err != nil {
					return nil, wrapVCSError(err)
				}
				return diff, nil
			},
		},
		{
			Name:        "vcs.read_blob",
			Description: "Read file contents at a given Git revision from the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"rev":{"type":"string","description":"Git revision such as HEAD"},"path":{"type":"string","description":"Repository-relative file path"},"max_bytes":{"type":"integer","description":"Maximum bytes to return"}},"required":["rev","path"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Rev      string `json:"rev"`
					Path     string `json:"path"`
					MaxBytes int    `json:"max_bytes"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Rev) == "" {
					return nil, fmt.Errorf("%w: rev must not be empty", ErrInvalidArguments)
				}
				if strings.TrimSpace(in.Path) == "" {
					return nil, fmt.Errorf("%w: path must not be empty", ErrInvalidArguments)
				}
				if in.MaxBytes < 0 {
					return nil, fmt.Errorf("%w: max_bytes must be non-negative", ErrInvalidArguments)
				}
				blob, err := driver.ReadBlob(ctx, workDir, in.Rev, in.Path, in.MaxBytes)
				if err != nil {
					return nil, wrapVCSError(err)
				}
				return ReadBlobOutput{
					Path:      blob.Path,
					Content:   string(blob.Content),
					Truncated: blob.Truncated,
				}, nil
			},
		},
		{
			Name:        "vcs.commit",
			Description: "Stage optional paths and create a Git commit in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"message":{"type":"string","description":"Commit message"},"paths":{"type":"array","items":{"type":"string"},"description":"Optional repository-relative paths to stage and commit"}},"required":["message"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Message string   `json:"message"`
					Paths   []string `json:"paths"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Message) == "" {
					return nil, fmt.Errorf("%w: message must not be empty", ErrInvalidArguments)
				}
				sha, err := driver.Commit(ctx, workDir, in.Message, in.Paths)
				if err != nil {
					return nil, wrapVCSError(err)
				}
				return CommitOutput{SHA: sha}, nil
			},
		},
		{
			Name:        "vcs.push",
			Description: "Push a branch to a remote from the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"remote":{"type":"string","description":"Remote name (e.g. origin)"},"branch":{"type":"string","description":"Branch name to push"}},"required":["remote","branch"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Remote string `json:"remote"`
					Branch string `json:"branch"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Remote) == "" {
					return nil, fmt.Errorf("%w: remote must not be empty", ErrInvalidArguments)
				}
				if strings.TrimSpace(in.Branch) == "" {
					return nil, fmt.Errorf("%w: branch must not be empty", ErrInvalidArguments)
				}
				if err := driver.Push(ctx, workDir, in.Remote, in.Branch); err != nil {
					return nil, wrapVCSError(err)
				}
				return PushOutput{
					Remote: in.Remote,
					Branch: in.Branch,
					OK:     true,
				}, nil
			},
		},
		{
			Name:        "vcs.revert",
			Description: "Discard working tree changes for one or more repository-relative paths.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"paths":{"type":"array","items":{"type":"string"},"description":"Repository-relative paths to revert"}},"required":["paths"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Paths []string `json:"paths"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if len(in.Paths) == 0 {
					return nil, fmt.Errorf("%w: paths must not be empty", ErrInvalidArguments)
				}
				if err := driver.Revert(ctx, workDir, in.Paths); err != nil {
					return nil, wrapVCSError(err)
				}
				return RevertOutput{
					Paths: in.Paths,
					OK:    true,
				}, nil
			},
		},
	}

	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}

func wrapVCSError(err error) error {
	if errors.Is(err, vcs.ErrInvalidArgument) {
		return fmt.Errorf("%w: %v", ErrInvalidArguments, err)
	}
	return err
}
