package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

func RegisterUITools(reg *ToolRegistry, cfg UIToolsConfig) error {
	if reg == nil {
		return errors.New("mcp: nil tool registry")
	}
	if cfg.Sink == nil {
		return errors.New("mcp: ui block sink must not be nil")
	}

	sink := cfg.Sink
	maxBytes := cfg.MaxEventBytes
	if maxBytes <= 0 || maxBytes > MaxUIBlockBytes {
		maxBytes = MaxUIBlockBytes
	}
	timeout := cfg.Timeout

	defs := []ToolDefinition{
		{
			Name:        "ui.show_code_blob",
			Description: "Emit a focused code blob UI block to the session event sink.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"File path for the code snippet"},"language":{"type":"string","description":"Syntax highlighting language"},"title":{"type":"string","description":"Optional block title"},"start_line":{"type":"integer","description":"Optional 1-based starting line number"},"content":{"type":"string","description":"Code content to display"}},"required":["content"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Path      string `json:"path"`
					Language  string `json:"language"`
					Title     string `json:"title"`
					StartLine int    `json:"start_line"`
					Content   string `json:"content"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Content) == "" {
					return nil, fmt.Errorf("%w: content must not be empty", ErrInvalidArguments)
				}
				if in.StartLine < 0 {
					return nil, fmt.Errorf("%w: start_line must be non-negative", ErrInvalidArguments)
				}

				ev := UIBlockEvent{
					Kind:      EventKindBlock,
					BlockType: UIBlockCodeBlob,
					Title:     strings.TrimSpace(in.Title),
					Path:      strings.TrimSpace(in.Path),
					Language:  strings.TrimSpace(in.Language),
					StartLine: in.StartLine,
					Content:   in.Content,
				}
				return emitUIBlock(ctx, sink, ev, maxBytes)
			},
		},
		{
			Name:        "ui.show_diff_hunk",
			Description: "Emit a focused unified diff hunk UI block to the session event sink.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"File path for the diff hunk"},"title":{"type":"string","description":"Optional block title"},"start_line":{"type":"integer","description":"Optional starting line number"},"hunk":{"type":"string","description":"Unified diff hunk content"}},"required":["hunk"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Path      string `json:"path"`
					Title     string `json:"title"`
					StartLine int    `json:"start_line"`
					Hunk      string `json:"hunk"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Hunk) == "" {
					return nil, fmt.Errorf("%w: hunk must not be empty", ErrInvalidArguments)
				}
				if in.StartLine < 0 {
					return nil, fmt.Errorf("%w: start_line must be non-negative", ErrInvalidArguments)
				}

				ev := UIBlockEvent{
					Kind:      EventKindBlock,
					BlockType: UIBlockDiffHunk,
					Title:     strings.TrimSpace(in.Title),
					Path:      strings.TrimSpace(in.Path),
					StartLine: in.StartLine,
					Content:   in.Hunk,
				}
				return emitUIBlock(ctx, sink, ev, maxBytes)
			},
		},
		{
			Name:        "ui.show_markdown",
			Description: "Emit a focused markdown UI block to the session event sink.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string","description":"Optional block title"},"content":{"type":"string","description":"Markdown content to display"}},"required":["content"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Title   string `json:"title"`
					Content string `json:"content"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Content) == "" {
					return nil, fmt.Errorf("%w: content must not be empty", ErrInvalidArguments)
				}

				ev := UIBlockEvent{
					Kind:      EventKindBlock,
					BlockType: UIBlockMarkdown,
					Title:     strings.TrimSpace(in.Title),
					Content:   in.Content,
				}
				return emitUIBlock(ctx, sink, ev, maxBytes)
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

func emitUIBlock(ctx context.Context, sink UIBlockSink, ev UIBlockEvent, maxBytes int) (UIBlockOutput, error) {
	fitted, err := fitUIBlockEvent(ev, maxBytes)
	if err != nil {
		return UIBlockOutput{}, err
	}
	if err := sink.EmitUIBlock(ctx, fitted); err != nil {
		return UIBlockOutput{}, err
	}
	return UIBlockOutput{
		Emitted:       true,
		Kind:          fitted.Kind,
		BlockType:     fitted.BlockType,
		Truncated:     fitted.Truncated,
		OriginalBytes: fitted.OriginalBytes,
	}, nil
}

func fitUIBlockEvent(ev UIBlockEvent, maxBytes int) (UIBlockEvent, error) {
	initialEncoded, err := json.Marshal(ev)
	if err != nil {
		return UIBlockEvent{}, err
	}
	if len(initialEncoded) <= maxBytes {
		return ev, nil
	}

	originalContent := ev.Content
	ev.Truncated = true
	ev.OriginalBytes = len(initialEncoded)
	ev.Content = ""

	emptyEncoded, err := json.Marshal(ev)
	if err != nil {
		return UIBlockEvent{}, err
	}
	if len(emptyEncoded) > maxBytes {
		return UIBlockEvent{}, fmt.Errorf("%w: ui block metadata exceeds max event size (%d bytes)", ErrInvalidArguments, maxBytes)
	}

	lo := 0
	hi := len(originalContent)
	if hi > maxBytes {
		hi = maxBytes
	}
	best := ""

	for lo <= hi {
		mid := lo + (hi-lo)/2
		candidate := truncateUTF8Prefix(originalContent, mid)
		ev.Content = candidate
		encoded, err := json.Marshal(ev)
		if err != nil {
			return UIBlockEvent{}, err
		}
		if len(encoded) <= maxBytes {
			best = candidate
			lo = mid + 1
		} else {
			hi = len(candidate) - 1
		}
	}

	ev.Content = best
	return ev, nil
}

func truncateUTF8Prefix(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
