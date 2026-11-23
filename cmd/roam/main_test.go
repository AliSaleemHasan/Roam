package main_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func buildRoamBinary(t *testing.T) (string, string) {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "roam")
	cmd := exec.Command("go", "build", "-o", binPath, "./cmd/roam")
	cmd.Dir = repoRoot(t)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CGO_ENABLED=0 go build ./cmd/roam failed: %v\n%s", err, string(out))
	}
	return binPath, string(out)
}

func runBinary(binPath string, args ...string) (stdout, stderr string, exitCode int, err error) {
	cmd := exec.Command(binPath, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	runErr := cmd.Run()
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			return outBuf.String(), errBuf.String(), exitErr.ExitCode(), nil
		}
		return outBuf.String(), errBuf.String(), -1, runErr
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

func TestBuildWithCGODisabled(t *testing.T) {
	binPath, buildOut := buildRoamBinary(t)

	if strings.TrimSpace(buildOut) != "" {
		t.Fatalf("expected zero compiler warnings, got:\n%s", buildOut)
	}
	info, err := os.Stat(binPath)
	if err != nil {
		t.Fatalf("built binary missing: %v", err)
	}
	if info.Size() == 0 {
		t.Fatalf("built binary is empty")
	}
}

func TestCLIVersion(t *testing.T) {
	binPath, _ := buildRoamBinary(t)

	stdout, stderr, code, err := runBinary(binPath, "version")
	if err != nil {
		t.Fatalf("exec roam version: %v", err)
	}
	if code != 0 {
		t.Fatalf("roam version exit code = %d, want 0 (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Fatalf("roam version printed empty stdout (stderr=%q)", stderr)
	}
}

func TestCLIHelp(t *testing.T) {
	binPath, _ := buildRoamBinary(t)

	stdout, stderr, code, err := runBinary(binPath, "--help")
	if err != nil {
		t.Fatalf("exec roam --help: %v", err)
	}
	if code != 0 {
		t.Fatalf("roam --help exit code = %d, want 0 (stdout=%q stderr=%q)", code, stdout, stderr)
	}

	output := stdout + "\n" + stderr
	requiredCommands := []string{"up", "devices", "provider", "agent", "status", "version"}
	for _, subcmd := range requiredCommands {
		if !strings.Contains(output, subcmd) {
			t.Errorf("roam --help output missing subcommand %q:\n%s", subcmd, output)
		}
	}
}

func TestCLIUnknownSubcommand(t *testing.T) {
	binPath, _ := buildRoamBinary(t)

	stdout, stderr, code, err := runBinary(binPath, "nonexistent-subcommand")
	if err != nil {
		t.Fatalf("exec roam nonexistent-subcommand: %v", err)
	}
	if code != 2 {
		t.Fatalf("unknown subcommand exit code = %d, want 2 (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatalf("expected error message on stderr for unknown subcommand, got empty stderr (stdout=%q)", stdout)
	}
	lowerErr := strings.ToLower(stderr)
	if !strings.Contains(lowerErr, "unknown") && !strings.Contains(lowerErr, "nonexistent-subcommand") {
		t.Fatalf("stderr %q does not describe the unknown subcommand", stderr)
	}
}

func TestGitignoreRules(t *testing.T) {
	root := repoRoot(t)

	ignoredPaths := []string{
		".obsidian/workspace.json",
		"merge-test/sample.txt",
		"bin/roam",
		"roam.db",
		"roam.db-wal",
		"roam.db-shm",
	}
	for _, p := range ignoredPaths {
		cmd := exec.Command("git", "check-ignore", "--no-index", p)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("expected %q to be ignored by .gitignore (err=%v, out=%q)", p, err, string(out))
		}
	}

	cmd := exec.Command("git", "check-ignore", "--no-index", "cmd/roam/main.go")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Errorf("expected cmd/roam/main.go not to be ignored, but git check-ignore matched: %q", string(out))
	}
}
