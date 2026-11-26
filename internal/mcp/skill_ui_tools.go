package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/AliSaleemHasan/roam/internal/skill"
)

const (
	EventKindBlock  = "event.block"
	MaxUIBlockBytes = 256 * 1024
)

var ErrSkillNotFound = errors.New("mcp: skill not found")

type SkillToolsConfig struct {
	Registry    *skill.SkillRegistry
	ProjectDirs []string
	Timeout     time.Duration
}

type SkillReadOutput struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Path        string      `json:"path"`
	Scope       skill.Scope `json:"scope"`
	ProjectDir  string      `json:"project_dir,omitempty"`
	Content     string      `json:"content"`
}

type UIBlockType string

const (
	UIBlockCodeBlob UIBlockType = "code_blob"
	UIBlockDiffHunk UIBlockType = "diff_hunk"
	UIBlockMarkdown UIBlockType = "markdown"
)

type UIBlockEvent struct {
	Kind          string      `json:"kind"`
	BlockType     UIBlockType `json:"block_type"`
	Title         string      `json:"title,omitempty"`
	Path          string      `json:"path,omitempty"`
	Language      string      `json:"language,omitempty"`
	StartLine     int         `json:"start_line,omitempty"`
	Content       string      `json:"content"`
	Truncated     bool        `json:"truncated"`
	OriginalBytes int         `json:"original_bytes,omitempty"`
}

type UIBlockSink interface {
	EmitUIBlock(ctx context.Context, event UIBlockEvent) error
}

type UIBlockSinkFunc func(ctx context.Context, event UIBlockEvent) error

func (f UIBlockSinkFunc) EmitUIBlock(ctx context.Context, event UIBlockEvent) error {
	return f(ctx, event)
}

type UIToolsConfig struct {
	Sink          UIBlockSink
	MaxEventBytes int
	Timeout       time.Duration
}

type UIBlockOutput struct {
	Emitted       bool        `json:"emitted"`
	Kind          string      `json:"kind"`
	BlockType     UIBlockType `json:"block_type"`
	Truncated     bool        `json:"truncated"`
	OriginalBytes int         `json:"original_bytes,omitempty"`
}

func RegisterSkillTools(reg *ToolRegistry, cfg SkillToolsConfig) error {
	return errors.New("not implemented")
}

func RegisterUITools(reg *ToolRegistry, cfg UIToolsConfig) error {
	return errors.New("not implemented")
}
