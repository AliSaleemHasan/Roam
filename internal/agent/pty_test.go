package agent

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	ptyHelperEnvKey   = "GO_WANT_PTY_HELPER"
	ptyHelperModeEnv  = "PTY_HELPER_MODE"
	ptyHelperPIDFile  = "PTY_HELPER_PID_FILE"
	ptyAllowedEnvKey  = "ROAM_PTY_ALLOWED"
	ptyBlockedEnvKey  = "ROAM_PTY_BLOCKED"
)

func newTestPTYAdapter(t *testing.T, mode string, promptRegex string, stripANSI bool, extraAllowlist ...string) *PTYAdapter {
	t.Helper()
	t.Setenv(ptyHelperEnvKey, "1")
	t.Setenv(ptyHelperModeEnv, mode)

	allowlist := append([]string{
		ptyHelperEnvKey,
		ptyHelperModeEnv,
	}, extraAllowlist...)

	return NewPTYAdapter(PTYConfig{
		Agent: config.AgentSpec{
			ID:           "fake-pty",
			Protocol:     config.ProtocolPTY,
			Command:      os.Args[0],
			Args:         []string{"-test.run=^TestPTYHelperProcess$"},
			EnvAllowlist: allowlist,
			PromptRegex:  promptRegex,
		},
		StripANSI: stripANSI,
	})
}

func TestPTYAdapter_SpawnsRealPTYStreamsStrippedOutputEnforcesEnvAllowlistAndAcceptsInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	t.Setenv(ptyAllowedEnvKey, "allowed-value")
	t.Setenv(ptyBlockedEnvKey, "secret-must-not-leak")

	adapter := newTestPTYAdapter(t, "stream", "", true, ptyAllowedEnvKey)
	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID: "pty-stream-1",
		WorkDir:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	defer func() {
		_ = adapter.Stop(ctx, handle.SessionID)
	}()

	var combined strings.Builder
	readUntil := func(needle string) {
		t.Helper()
		for !strings.Contains(combined.String(), needle) {
			select {
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %q in PTY output; got %q", needle, combined.String())
			case ev, ok := <-handle.Events:
				if !ok {
					t.Fatalf("event channel closed before %q arrived; got %q", needle, combined.String())
				}
				switch ev.Type {
				case EventChunk:
					if ev.Chunk != nil {
						combined.WriteString(ev.Chunk.Text)
					}
				case EventBlock:
					if ev.Block != nil && ev.Block.Kind == "terminal" {
						combined.WriteString(ev.Block.Content)
					}
				case EventError:
					t.Fatalf("unexpected EventError: %+v", ev.Error)
				}
			}
		}
	}

	readUntil("READY:green-line")

	out := combined.String()
	if !strings.Contains(out, "IS_A_TTY=true") {
		t.Fatalf("expected child process to run inside a real PTY, got output %q", out)
	}
	if !strings.Contains(out, "ENV_ALLOWED=allowed-value") {
		t.Fatalf("expected allowlisted env var in child output, got %q", out)
	}
	if strings.Contains(out, "secret-must-not-leak") {
		t.Fatalf("blocked env var leaked into PTY child environment: %q", out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("expected ANSI escape sequences to be stripped when StripANSI=true, got %q", out)
	}

	if err := adapter.SendInput(ctx, handle.SessionID, Input{Text: "hello from roam"}); err != nil {
		t.Fatalf("SendInput failed: %v", err)
	}

	readUntil("ECHO:hello from roam")
}

func TestPTYAdapter_DetectsPromptRegexAndRelaysPermissionDecisions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	adapter := newTestPTYAdapter(t, "prompt", `\[y/N\]`, true)
	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID: "pty-prompt-1",
		WorkDir:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	defer func() {
		_ = adapter.Stop(ctx, handle.SessionID)
	}()

	replies := []PermissionReply{
		{Decision: PermissionAllow},
		{Decision: PermissionDeny},
		{Decision: PermissionAllow, Text: "custom-branch"},
	}

	var combined strings.Builder
	promptIndex := 0

	for !strings.Contains(combined.String(), "DECISION_3:custom-branch") {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for permission relay (promptIndex=%d, output=%q)", promptIndex, combined.String())
		case ev, ok := <-handle.Events:
			if !ok {
				t.Fatalf("event channel closed early (promptIndex=%d, output=%q)", promptIndex, combined.String())
			}
			switch ev.Type {
			case EventChunk:
				if ev.Chunk != nil {
					combined.WriteString(ev.Chunk.Text)
				}
			case EventBlock:
				if ev.Block != nil && ev.Block.Kind == "terminal" {
					combined.WriteString(ev.Block.Content)
				}
			case EventPermission:
				if ev.Permission == nil || ev.Permission.ID == "" {
					t.Fatalf("invalid EventPermission payload: %+v", ev.Permission)
				}
				if promptIndex >= len(replies) {
					t.Fatalf("received more permission prompts than expected (%d)", promptIndex+1)
				}
				reply := replies[promptIndex]
				reply.PermissionID = ev.Permission.ID
				promptIndex++
				if err := adapter.RespondPermission(ctx, handle.SessionID, reply); err != nil {
					t.Fatalf("RespondPermission #%d failed: %v", promptIndex, err)
				}
			case EventError:
				t.Fatalf("unexpected EventError: %+v", ev.Error)
			}
		}
	}

	if promptIndex != len(replies) {
		t.Fatalf("expected %d permission prompts, got %d", len(replies), promptIndex)
	}

	out := combined.String()
	for _, want := range []string{"DECISION_1:y", "DECISION_2:n", "DECISION_3:custom-branch"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in PTY output, got %q", want, out)
		}
	}
}

func TestPTYAdapter_StopTerminatesSubprocessGroupWithZeroOrphans(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pidFile := filepath.Join(t.TempDir(), "pids.txt")
	t.Setenv(ptyHelperPIDFile, pidFile)

	adapter := newTestPTYAdapter(t, "orphan", "", true, ptyHelperPIDFile)
	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID: "pty-stop-1",
		WorkDir:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}

	var combined strings.Builder
	for !strings.Contains(combined.String(), "SPAWNED_CHILD") {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for helper to spawn child; got %q", combined.String())
		case ev, ok := <-handle.Events:
			if !ok {
				t.Fatalf("event channel closed before child spawned; got %q", combined.String())
			}
			if ev.Type == EventChunk && ev.Chunk != nil {
				combined.WriteString(ev.Chunk.Text)
			}
			if ev.Type == EventBlock && ev.Block != nil && ev.Block.Kind == "terminal" {
				combined.WriteString(ev.Block.Content)
			}
		}
	}

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 PIDs (helper and child), got %q", string(raw))
	}

	helperPID, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil {
		t.Fatalf("parse helper PID: %v", err)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(lines[1]))
	if err != nil {
		t.Fatalf("parse child PID: %v", err)
	}

	t.Cleanup(func() {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		_ = syscall.Kill(helperPID, syscall.SIGKILL)
	})

	if err := syscall.Kill(childPID, 0); err != nil {
		t.Fatalf("expected child process %d to be alive before Stop: %v", childPID, err)
	}

	if err := adapter.Stop(ctx, handle.SessionID); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	waitProcessDead(t, helperPID, 2*time.Second)
	waitProcessDead(t, childPID, 2*time.Second)
}

func waitProcessDead(t *testing.T, pid int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive after %s (orphan leak)", pid, timeout)
}

func TestPTYHelperProcess(t *testing.T) {
	if os.Getenv(ptyHelperEnvKey) != "1" {
		return
	}

	mode := os.Getenv(ptyHelperModeEnv)
	switch mode {
	case "stream":
		fi, err := os.Stdout.Stat()
		isTTY := err == nil && (fi.Mode()&os.ModeCharDevice) != 0
		fmt.Printf("IS_A_TTY=%v\n", isTTY)
		fmt.Printf("ENV_ALLOWED=%s\n", os.Getenv(ptyAllowedEnvKey))
		fmt.Printf("ENV_BLOCKED=%s\n", os.Getenv(ptyBlockedEnvKey))
		fmt.Print("\x1b[32mREADY:green-line\x1b[0m\n")

		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			fmt.Printf("ECHO:%s\n", line)
		}
		os.Exit(0)

	case "prompt":
		scanner := bufio.NewScanner(os.Stdin)
		prompts := []string{
			"Apply changes to main.go? [y/N] ",
			"Delete old.go? [y/N] ",
			"Override branch name? [y/N] ",
		}
		for i, p := range prompts {
			fmt.Print(p)
			if !scanner.Scan() {
				os.Exit(2)
			}
			reply := strings.TrimSpace(scanner.Text())
			fmt.Printf("DECISION_%d:%s\n", i+1, reply)
		}
		os.Exit(0)

	case "orphan":
		child := exec.Command(os.Args[0], "-test.run=^TestPTYHelperProcess$")
		child.Env = append(os.Environ(), ptyHelperModeEnv+"=child")
		if err := child.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "spawn child failed: %v\n", err)
			os.Exit(3)
		}
		pidContent := fmt.Sprintf("%d\n%d\n", os.Getpid(), child.Process.Pid)
		if err := os.WriteFile(os.Getenv(ptyHelperPIDFile), []byte(pidContent), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "write pid file failed: %v\n", err)
			os.Exit(4)
		}
		fmt.Println("SPAWNED_CHILD")
		time.Sleep(30 * time.Second)
		os.Exit(0)

	case "child":
		time.Sleep(30 * time.Second)
		os.Exit(0)

	default:
		fmt.Fprintf(os.Stderr, "unknown PTY helper mode: %q\n", mode)
		os.Exit(1)
	}
}
