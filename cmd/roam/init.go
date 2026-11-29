package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

var initStdin io.Reader = os.Stdin

// initIsTerminal reports whether os.Stdin is a terminal.
// Tests replace this; a real terminal is asked.
var initIsTerminal = func() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func runInit(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config-dir", "", "configuration directory (default: the .roam directory in the home directory)")
	rootFlag := fs.String("root", "", "existing directory that holds projects; skips the prompt")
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

	given := strings.TrimSpace(*rootFlag)
	var (
		root    string
		created bool
	)
	if given != "" {
		var err error
		root, err = existingWorkspaceRoot(given)
		if err != nil {
			fmt.Fprintf(stderr, "roam init: %v\n", err)
			return 1
		}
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

	if given == "" {
		var err error
		root, created, err = chooseWorkspaceRoot(stdout)
		if err != nil {
			fmt.Fprintf(stderr, "roam init: %v\n", err)
			return 1
		}
	}
	if created {
		fmt.Fprintf(stdout, "Created %s\n", root)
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

// existingWorkspaceRoot returns an absolute directory for --root.
// It does not resolve a symlink into a different root, and it does not create the directory.
func existingWorkspaceRoot(given string) (string, error) {
	abs, _, err := materializeWorkspaceRoot(given, given, false)
	return abs, err
}

// chooseWorkspaceRoot asks on a terminal and may create the chosen directory.
func chooseWorkspaceRoot(stdout io.Writer) (string, bool, error) {
	if !initIsTerminal() {
		return "", false, errors.New("no terminal to ask which folder holds projects; pass --root")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", false, errors.New("home directory could not be resolved")
	}
	suggestion := filepath.Join(home, "code")
	fmt.Fprintf(stdout, "Workspace root [%s]: ", suggestion)
	line, err := readInitLine()
	if err != nil {
		return "", false, err
	}
	chosen := suggestion
	if typed := strings.TrimSpace(line); typed != "" {
		chosen = expandTypedRoot(typed, home)
	}
	return materializeWorkspaceRoot(chosen, chosen, true)
}

func readInitLine() (string, error) {
	line, err := bufio.NewReader(initStdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read workspace root: %w", err)
	}
	return line, nil
}

// expandTypedRoot maps a leading ~ or ~/ to the home directory.
// Any other path is returned unchanged so a relative path stays relative.
func expandTypedRoot(line, home string) string {
	if line == "~" {
		return home
	}
	if len(line) >= 2 && line[0] == '~' && (line[1] == '/' || line[1] == '\\') {
		return filepath.Join(home, line[2:])
	}
	return line
}

// materializeWorkspaceRoot returns an absolute directory.
// It does not resolve a symlink into a different root.
// When create is set, a missing directory is created with os.Mkdir
// only when its parent already exists.
func materializeWorkspaceRoot(candidate, display string, create bool) (string, bool, error) {
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", false, fmt.Errorf("%s: %w", display, err)
	}
	info, err := os.Stat(abs)
	if err == nil {
		if !info.IsDir() {
			return "", false, fmt.Errorf("%s is not an existing directory", display)
		}
		return abs, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", false, fmt.Errorf("%s: %w", display, err)
	}
	if !create {
		return "", false, fmt.Errorf("%s is not an existing directory", display)
	}
	parent := filepath.Dir(abs)
	parentInfo, perr := os.Stat(parent)
	if perr != nil {
		if errors.Is(perr, os.ErrNotExist) {
			return "", false, fmt.Errorf("%s: parent is not an existing directory", display)
		}
		return "", false, fmt.Errorf("%s: %w", display, perr)
	}
	if !parentInfo.IsDir() {
		return "", false, fmt.Errorf("%s: parent is not an existing directory", display)
	}
	if err := os.Mkdir(abs, 0o755); err != nil {
		return "", false, fmt.Errorf("create %s: %w", abs, err)
	}
	return abs, true, nil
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
