package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

var initStdin io.Reader = os.Stdin
var initIsTerminal = func() bool { return false }

func runInit(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config-dir", "", "configuration directory (default: ~/.roam)")
	rootFlag := fs.String("root", "", "existing directory that may hold projects (default: current directory)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam init [--config-dir dir] [--root dir]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(stderr, "roam init: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	root, err := workspaceRoot(*rootFlag)
	if err != nil {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}

	cfgDir, err := resolveConfigDir(*configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}
	path := filepath.Join(cfgDir, "config.yaml")
	if _, err := os.Lstat(path); err == nil {
		fmt.Fprintf(stdout, "%s already exists and was left unchanged\n", path)
		return 0
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}

	data, err := workspaceRootsYAML(root)
	if err != nil {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}
	if err := validateYAMLBytes(cfgDir, "config.yaml", data); err != nil {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}
	if err := writeYAMLBytes(path, data); err != nil {
		fmt.Fprintf(stderr, "roam init: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s\nA project path must be inside %s\n", path, root)
	return 0
}

// workspaceRoot returns an absolute directory.
// It does not resolve symlinks into a different root, and it does not create the directory.
func workspaceRoot(rootFlag string) (string, error) {
	given := strings.TrimSpace(rootFlag)
	candidate := given
	if candidate == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("current directory: %w", err)
		}
		candidate = wd
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("%s: %w", candidate, err)
	}
	named := abs
	if given != "" {
		named = given
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s is not an existing directory", named)
		}
		return "", fmt.Errorf("%s: %w", named, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not an existing directory", named)
	}
	return abs, nil
}

func workspaceRootsYAML(root string) ([]byte, error) {
	doc := &yaml.Node{
		Kind: yaml.DocumentNode,
		Content: []*yaml.Node{{
			Kind: yaml.MappingNode,
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: "workspace_roots", Tag: "!!str"},
				{
					Kind: yaml.SequenceNode,
					Content: []*yaml.Node{{
						Kind:  yaml.ScalarNode,
						Tag:   "!!str",
						Value: root,
						Style: yaml.DoubleQuotedStyle,
					}},
				},
			},
		}},
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
