package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/forge"
)

func RegisterForgeTools(reg *ToolRegistry, cfg ForgeToolsConfig) error {
	if reg == nil {
		return errors.New("mcp: nil tool registry")
	}
	if cfg.Driver == nil {
		return errors.New("mcp: forge driver must not be nil")
	}
	owner := strings.TrimSpace(cfg.Owner)
	repo := strings.TrimSpace(cfg.Repo)
	if owner == "" || repo == "" {
		return errors.New("mcp: forge owner and repo must not be empty")
	}

	driver := cfg.Driver
	timeout := cfg.Timeout

	defs := []ToolDefinition{
		{
			Name:        "forge.list_prs",
			Description: "List pull requests for the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"state":{"type":"string","description":"PR state filter (e.g. open, closed, all)"},"page":{"type":"integer","description":"Page number"},"size":{"type":"integer","description":"Page size"}}}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					State string `json:"state"`
					Page  int    `json:"page"`
					Size  int    `json:"size"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Page < 0 || in.Size < 0 {
					return nil, fmt.Errorf("%w: page and size must be non-negative", ErrInvalidArguments)
				}
				prs, err := driver.ListPRs(ctx, owner, repo, forge.ListPRsOptions{
					State: in.State,
					Page:  in.Page,
					Size:  in.Size,
				})
				if err != nil {
					return nil, err
				}
				if prs == nil {
					prs = []forge.PullRequest{}
				}
				return prs, nil
			},
		},
		{
			Name:        "forge.get_pr",
			Description: "Fetch metadata for a pull request in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer","description":"Pull request number"}},"required":["number"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Number int `json:"number"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Number <= 0 {
					return nil, fmt.Errorf("%w: number must be positive", ErrInvalidArguments)
				}
				return driver.GetPR(ctx, owner, repo, in.Number)
			},
		},
		{
			Name:        "forge.get_pr_diff",
			Description: "Fetch changed files and patches for a pull request in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer","description":"Pull request number"}},"required":["number"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Number int `json:"number"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Number <= 0 {
					return nil, fmt.Errorf("%w: number must be positive", ErrInvalidArguments)
				}
				changes, err := driver.GetPRDiff(ctx, owner, repo, in.Number)
				if err != nil {
					return nil, err
				}
				if changes == nil {
					changes = []forge.FileChange{}
				}
				return changes, nil
			},
		},
		{
			Name:        "forge.comment_pr",
			Description: "Post a comment on a pull request in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer","description":"Pull request number"},"body":{"type":"string","description":"Comment body text"}},"required":["number","body"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Number int    `json:"number"`
					Body   string `json:"body"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Number <= 0 {
					return nil, fmt.Errorf("%w: number must be positive", ErrInvalidArguments)
				}
				if strings.TrimSpace(in.Body) == "" {
					return nil, fmt.Errorf("%w: body must not be empty", ErrInvalidArguments)
				}
				return driver.CommentPR(ctx, owner, repo, in.Number, in.Body)
			},
		},
		{
			Name:        "forge.list_checks",
			Description: "List CI check statuses for a Git ref in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"ref":{"type":"string","description":"Git commit SHA, branch, or tag"}},"required":["ref"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Ref string `json:"ref"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Ref) == "" {
					return nil, fmt.Errorf("%w: ref must not be empty", ErrInvalidArguments)
				}
				checks, err := driver.ListChecks(ctx, owner, repo, in.Ref)
				if err != nil {
					return nil, err
				}
				if checks == nil {
					checks = []forge.CheckStatus{}
				}
				return checks, nil
			},
		},
		{
			Name:        "forge.merge_pr",
			Description: "Merge a pull request in the scoped repository.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer","description":"Pull request number"}},"required":["number"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Number int `json:"number"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if in.Number <= 0 {
					return nil, fmt.Errorf("%w: number must be positive", ErrInvalidArguments)
				}
				if err := driver.MergePR(ctx, owner, repo, in.Number); err != nil {
					return nil, err
				}
				return MergePROutput{
					Number: in.Number,
					Merged: true,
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
