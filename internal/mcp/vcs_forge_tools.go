package mcp

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/AliSaleemHasan/roam/internal/forge"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

type VCSToolsConfig struct {
	Driver  vcs.VCS
	WorkDir string
	Timeout time.Duration
}

type ForgeToolsConfig struct {
	Driver  forge.Forge
	Owner   string
	Repo    string
	Timeout time.Duration
}

type ReadBlobOutput struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

type CommitOutput struct {
	SHA string `json:"sha"`
}

type PushOutput struct {
	Remote string `json:"remote"`
	Branch string `json:"branch"`
	OK     bool   `json:"ok"`
}

type RevertOutput struct {
	Paths []string `json:"paths"`
	OK    bool     `json:"ok"`
}

type MergePROutput struct {
	Number int  `json:"number"`
	Merged bool `json:"merged"`
}

func decodeToolArgs(args json.RawMessage, dst any) error {
	if err := json.Unmarshal(args, dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidArguments, err)
	}
	return nil
}
