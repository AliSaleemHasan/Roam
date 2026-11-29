package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
)

func TestInitNoTerminalWithoutRootWritesNothing(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	setInitPrompt(t, false, strings.NewReader(""))

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir)
	out := stdout + stderr
	path := configPath(cfgDir)
	if fileExists(path) || code == 0 || !strings.Contains(out, "--root") {
		wrote := ""
		if fileExists(path) {
			if bundle, err := config.LoadDir(cfgDir); err == nil && len(bundle.Config.WorkspaceRoots) > 0 {
				wrote = bundle.Config.WorkspaceRoots[0]
			}
		}
		t.Fatalf("roam init with no terminal and no --root exit = %d, wrote workspace root %q (current directory %q); want non-zero, no config.yaml, and output containing --root\nstdout: %s\nstderr: %s", code, wrote, absWorkingDir(t), stdout, stderr)
	}
}

func TestInitEmptyLineWritesJoinedHomeCode(t *testing.T) {
	isolateHome(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("user home: %v", err)
	}
	want := filepath.Join(home, "code")
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("suggestion %s: want a missing directory before init, stat err = %v", want, err)
	}

	cfgDir := t.TempDir()
	setInitPrompt(t, true, strings.NewReader("\n"))

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir)
	if code != 0 {
		t.Fatalf("roam init empty answer exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	requireConfigFile(t, cfgDir)
	requireOnlyWorkspaceRoot(t, cfgDir, want)
	info, err := os.Stat(want)
	if err != nil {
		t.Fatalf("empty answer should create missing directory %s: %v", want, err)
	}
	if !info.IsDir() {
		t.Fatalf("%s exists but is not a directory", want)
	}
	requireProjectPathsInside(t, stdout, want)
}

func TestInitTypedAbsolutePathIsRoot(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	root, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatalf("abs typed root: %v", err)
	}
	if !filepath.IsAbs(root) {
		t.Fatalf("typed root %s is not absolute", root)
	}
	setInitPrompt(t, true, strings.NewReader(root+"\n"))

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir)
	if code != 0 {
		t.Fatalf("roam init typed path exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	requireConfigFile(t, cfgDir)
	requireOnlyWorkspaceRoot(t, cfgDir, root)
	requireProjectPathsInside(t, stdout, root)
}

func TestInitRootOverridesCurrentDirectory(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	root := t.TempDir()
	setInitPrompt(t, true, errOnRead{})

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir, "--root", root)
	if code != 0 {
		t.Fatalf("roam init --root exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	requireConfigFile(t, cfgDir)
	requireOnlyWorkspaceRoot(t, cfgDir, root)
	requireProjectPathsInside(t, stdout, root)
}

func TestInitSecondRunLeavesConfigBytesUnchanged(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	root := t.TempDir()
	args := []string{"init", "--config-dir", cfgDir, "--root", root}

	code, stdout, stderr := runCmd(context.Background(), args...)
	if code != 0 {
		t.Fatalf("first roam init exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	path := configPath(cfgDir)
	requireConfigFile(t, cfgDir)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	code, stdout, stderr = runCmd(context.Background(), args...)
	if code != 0 {
		t.Fatalf("second roam init exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s after second run: %v", path, err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("second roam init changed %s\nbefore: %q\nafter: %q", path, before, after)
	}
}

func TestInitExistingConfigIsLeftUnchanged(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	path := configPath(cfgDir)
	original := []byte("workspace_roots:\n  - \"/keep/this-root\"\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatalf("seed config.yaml: %v", err)
	}

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir)
	if code != 0 {
		t.Fatalf("roam init with existing config.yaml exit = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, original) {
		t.Fatalf("roam init modified existing config.yaml\n got: %q\nwant: %q", got, original)
	}
}

func TestInitMissingRootWritesNoConfig(t *testing.T) {
	isolateHome(t)
	cfgDir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing-workspace")
	setInitPrompt(t, true, errOnRead{})

	code, stdout, stderr := runCmd(context.Background(), "init", "--config-dir", cfgDir, "--root", missing)
	out := stdout + stderr
	if fileExists(configPath(cfgDir)) {
		t.Fatalf("roam init --root %s wrote %s; want no config.yaml\nstdout: %s\nstderr: %s", missing, configPath(cfgDir), stdout, stderr)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatalf("roam init created missing directory %s", missing)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat missing directory %s: %v", missing, err)
	}
	if code == 0 || !strings.Contains(out, missing) {
		t.Fatalf("roam init --root %s exit = %d, want non-zero and the missing path named in the output\nstdout: %s\nstderr: %s", missing, code, stdout, stderr)
	}
}

func setInitPrompt(t *testing.T, terminal bool, stdin io.Reader) {
	t.Helper()
	previousStdin := initStdin
	previousTerminal := initIsTerminal
	initStdin = stdin
	initIsTerminal = func() bool { return terminal }
	t.Cleanup(func() {
		initStdin = previousStdin
		initIsTerminal = previousTerminal
	})
}

type errOnRead struct{}

func (errOnRead) Read([]byte) (int, error) {
	return 0, os.ErrClosed
}

func absWorkingDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	abs, err := filepath.Abs(wd)
	if err != nil {
		t.Fatalf("abs %s: %v", wd, err)
	}
	return abs
}

func configPath(cfgDir string) string {
	return filepath.Join(cfgDir, "config.yaml")
}

func requireConfigFile(t *testing.T, cfgDir string) {
	t.Helper()
	path := configPath(cfgDir)
	if !fileExists(path) {
		t.Fatalf("roam init did not write %s", path)
	}
}

func requireOnlyWorkspaceRoot(t *testing.T, cfgDir, want string) {
	t.Helper()
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("load config directory %s: %v", cfgDir, err)
	}
	got := bundle.Config.WorkspaceRoots
	if len(got) != 1 || filepath.Clean(got[0]) != filepath.Clean(want) {
		t.Fatalf("workspace_roots = %#v, want [%q]", got, want)
	}
}

func requireProjectPathsInside(t *testing.T, stdout, root string) {
	t.Helper()
	lower := strings.ToLower(stdout)
	namesRoot := strings.Contains(stdout, root) || strings.Contains(lower, "that root")
	if strings.Contains(lower, "project path") && strings.Contains(lower, "must be inside") && namesRoot {
		return
	}
	t.Fatalf("stdout = %q, want it to say project paths must be inside %s", stdout, root)
}
