package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
)

func buildFakeAgent(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "fake-agent")
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./testdata/fake-agent failed: %v\n%s", err, string(out))
	}
	return binPath
}

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	trackedPath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(trackedPath, []byte("initial tracked content\n"), 0o644); err != nil {
		t.Fatalf("write tracked file: %v", err)
	}

	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	runGit("add", "README.md")
	runGit("commit", "-m", "initial commit")

	return dir
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestFakeAgent_ACPModeHappyPathPermissionAndResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bin := buildFakeAgent(t)
	workDir := initTempGitRepo(t)

	adapter := agent.NewACPAdapter(agent.ACPConfig{
		Agent: config.AgentSpec{
			ID:       "fake-agent-acp",
			Protocol: config.ProtocolACP,
			Command:  bin,
			Args:     []string{"--mode=acp"},
		},
	})

	handle, err := adapter.StartSession(ctx, agent.StartRequest{
		SessionID: "sess-acp-1",
		WorkDir:   workDir,
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if handle.NativeSessionID == "" {
		t.Fatal("expected non-empty NativeSessionID from ACP session/new")
	}

	sendErrCh := make(chan error, 1)
	go func() {
		sendErrCh <- adapter.SendInput(ctx, handle.SessionID, agent.Input{Text: "apply deterministic edit"})
	}()

	var chunks []string
	var sawPermission bool
	var sendDone bool

	for !sendDone {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for ACP prompt completion (sawPermission=%v, chunks=%q)", sawPermission, chunks)
		case err := <-sendErrCh:
			if err != nil {
				t.Fatalf("SendInput failed: %v", err)
			}
			sendDone = true
		case ev, ok := <-handle.Events:
			if !ok {
				t.Fatalf("ACP event channel closed before prompt completed (sawPermission=%v, chunks=%q)", sawPermission, chunks)
			}
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text != "" {
					chunks = append(chunks, ev.Chunk.Text)
				}
			case agent.EventPermission:
				if ev.Permission == nil || ev.Permission.ID == "" {
					t.Fatalf("received invalid EventPermission: %+v", ev.Permission)
				}
				sawPermission = true
				if err := adapter.RespondPermission(ctx, handle.SessionID, agent.PermissionReply{
					PermissionID: ev.Permission.ID,
					Decision:     agent.PermissionAllow,
				}); err != nil {
					t.Fatalf("RespondPermission failed: %v", err)
				}
			case agent.EventError:
				t.Fatalf("unexpected ACP EventError: %+v", ev.Error)
			}
		}
	}

drainFirst:
	for {
		select {
		case ev, ok := <-handle.Events:
			if !ok {
				break drainFirst
			}
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text != "" {
					chunks = append(chunks, ev.Chunk.Text)
				}
			case agent.EventError:
				t.Fatalf("unexpected ACP EventError: %+v", ev.Error)
			}
		default:
			break drainFirst
		}
	}

	if len(chunks) == 0 {
		t.Fatal("expected at least one streamed EventChunk in ACP happy path")
	}
	if !sawPermission {
		t.Fatal("expected native EventPermission callback in ACP happy path")
	}

	if err := adapter.Stop(ctx, handle.SessionID); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	resumedAdapter := agent.NewACPAdapter(agent.ACPConfig{
		Agent: config.AgentSpec{
			ID:       "fake-agent-acp-resume",
			Protocol: config.ProtocolACP,
			Command:  bin,
			Args:     []string{"--mode=acp", "--resume=" + handle.NativeSessionID},
		},
	})

	resumedHandle, err := resumedAdapter.Resume(ctx, agent.ResumeRequest{
		SessionID:       "sess-acp-resumed",
		NativeSessionID: handle.NativeSessionID,
		WorkDir:         workDir,
	})
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	defer func() {
		_ = resumedAdapter.Stop(ctx, resumedHandle.SessionID)
	}()

	if resumedHandle.NativeSessionID != handle.NativeSessionID {
		t.Fatalf("resumed NativeSessionID = %q, want %q", resumedHandle.NativeSessionID, handle.NativeSessionID)
	}

	resumeErrCh := make(chan error, 1)
	go func() {
		resumeErrCh <- resumedAdapter.SendInput(ctx, resumedHandle.SessionID, agent.Input{Text: "continue after resume"})
	}()

	var resumeChunks []string
	var resumeDone bool
	for !resumeDone {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for resumed ACP prompt (chunks=%q)", resumeChunks)
		case err := <-resumeErrCh:
			if err != nil {
				t.Fatalf("SendInput after Resume failed: %v", err)
			}
			resumeDone = true
		case ev, ok := <-resumedHandle.Events:
			if !ok {
				t.Fatal("resumed ACP event channel closed before prompt completed")
			}
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text != "" {
					resumeChunks = append(resumeChunks, ev.Chunk.Text)
				}
			case agent.EventPermission:
				if ev.Permission != nil {
					_ = resumedAdapter.RespondPermission(ctx, resumedHandle.SessionID, agent.PermissionReply{
						PermissionID: ev.Permission.ID,
						Decision:     agent.PermissionAllow,
					})
				}
			case agent.EventError:
				t.Fatalf("unexpected resumed ACP EventError: %+v", ev.Error)
			}
		}
	}

drainResume:
	for {
		select {
		case ev, ok := <-resumedHandle.Events:
			if !ok {
				break drainResume
			}
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text != "" {
					resumeChunks = append(resumeChunks, ev.Chunk.Text)
				}
			case agent.EventError:
				t.Fatalf("unexpected resumed ACP EventError: %+v", ev.Error)
			}
		default:
			break drainResume
		}
	}

	if len(resumeChunks) == 0 {
		t.Fatal("expected streamed chunk after ACP resume")
	}
}

func TestFakeAgent_PTYModeStreamsPromptsAndWritesDeterministicEdit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bin := buildFakeAgent(t)
	workDir := initTempGitRepo(t)

	adapter := agent.NewPTYAdapter(agent.PTYConfig{
		Agent: config.AgentSpec{
			ID:          "fake-agent-pty",
			Protocol:    config.ProtocolPTY,
			Command:     bin,
			Args:        []string{"--mode=pty"},
			PromptRegex: `Allow\? \[y/N\]`,
		},
		StripANSI: true,
	})

	handle, err := adapter.StartSession(ctx, agent.StartRequest{
		SessionID: "sess-pty-1",
		WorkDir:   workDir,
	})
	if err != nil {
		t.Fatalf("PTY StartSession failed: %v", err)
	}
	defer func() {
		_ = adapter.Stop(ctx, handle.SessionID)
	}()

	var output strings.Builder
	var sawPrompt bool

	for {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for PTY session (sawPrompt=%v, output=%q)", sawPrompt, output.String())
		case ev, ok := <-handle.Events:
			if !ok {
				goto done
			}
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil {
					output.WriteString(ev.Chunk.Text)
				}
			case agent.EventPermission:
				if ev.Permission == nil || ev.Permission.ID == "" {
					t.Fatalf("received invalid PTY EventPermission: %+v", ev.Permission)
				}
				if !strings.Contains(ev.Permission.Prompt, "Allow? [y/N]") {
					t.Fatalf("PTY permission prompt = %q, want substring %q", ev.Permission.Prompt, "Allow? [y/N]")
				}
				sawPrompt = true
				if err := adapter.RespondPermission(ctx, handle.SessionID, agent.PermissionReply{
					PermissionID: ev.Permission.ID,
					Decision:     agent.PermissionAllow,
				}); err != nil {
					t.Fatalf("PTY RespondPermission failed: %v", err)
				}
			case agent.EventError:
				t.Fatalf("unexpected PTY EventError: %+v", ev.Error)
			}
		}
	}

done:
	if strings.TrimSpace(output.String()) == "" {
		t.Fatal("expected streamed terminal output from PTY mode")
	}
	if !sawPrompt {
		t.Fatalf("expected PTY permission prompt matching Allow? [y/N], output was %q", output.String())
	}

	trackedDiff := gitOutput(t, workDir, "diff", "--name-only")
	untracked := gitOutput(t, workDir, "ls-files", "--others", "--exclude-standard")
	if trackedDiff == "" && untracked == "" {
		t.Fatalf("expected deterministic file write in %s after approving PTY prompt, but git working tree is clean", workDir)
	}
}

func TestFakeAgent_FailureInjectionWritesTrackedAndUntrackedEdits(t *testing.T) {
	bin := buildFakeAgent(t)

	cases := []struct {
		name     string
		flagVal  string
		wantKind agent.ErrorKind
	}{
		{
			name:     "token_limit",
			flagVal:  "token_limit",
			wantKind: agent.ErrorTokenLimit,
		},
		{
			name:     "crash",
			flagVal:  "crash",
			wantKind: agent.ErrorProcessCrash,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			workDir := initTempGitRepo(t)

			adapter := agent.NewACPAdapter(agent.ACPConfig{
				Agent: config.AgentSpec{
					ID:       "fake-agent-fail-" + tc.name,
					Protocol: config.ProtocolACP,
					Command:  bin,
					Args:     []string{"--mode=acp", "--fail-after-edit=" + tc.flagVal},
				},
			})

			handle, err := adapter.StartSession(ctx, agent.StartRequest{
				SessionID: "sess-fail-" + tc.name,
				WorkDir:   workDir,
			})
			if err != nil {
				t.Fatalf("StartSession failed: %v", err)
			}
			defer func() {
				_ = adapter.Stop(ctx, handle.SessionID)
			}()

			sendErrCh := make(chan error, 1)
			go func() {
				sendErrCh <- adapter.SendInput(ctx, handle.SessionID, agent.Input{Text: "trigger failure after edit"})
			}()

			var sendErr error
			for {
				select {
				case <-ctx.Done():
					t.Fatalf("timed out waiting for %s failure injection", tc.name)
				case err := <-sendErrCh:
					sendErr = err
					goto checkErr
				case ev, ok := <-handle.Events:
					if !ok {
						select {
						case err := <-sendErrCh:
							sendErr = err
						case <-ctx.Done():
							t.Fatalf("event channel closed and timed out waiting for SendInput error in %s", tc.name)
						}
						goto checkErr
					}
					if ev.Type == agent.EventPermission && ev.Permission != nil {
						_ = adapter.RespondPermission(ctx, handle.SessionID, agent.PermissionReply{
							PermissionID: ev.Permission.ID,
							Decision:     agent.PermissionAllow,
						})
					}
				}
			}

		checkErr:
			if sendErr == nil {
				t.Fatalf("expected error with kind %s, got nil", tc.wantKind)
			}
			var agentErr *agent.AgentError
			if !errors.As(sendErr, &agentErr) {
				t.Fatalf("expected *agent.AgentError, got %T (%v)", sendErr, sendErr)
			}
			if agentErr.Kind != tc.wantKind {
				t.Fatalf("AgentError.Kind = %q, want %q (err: %v)", agentErr.Kind, tc.wantKind, agentErr)
			}

			trackedDiff := gitOutput(t, workDir, "diff", "--name-only")
			if trackedDiff == "" {
				t.Fatalf("expected tracked file edit before %s failure, but git diff is empty", tc.name)
			}
			untracked := gitOutput(t, workDir, "ls-files", "--others", "--exclude-standard")
			if untracked == "" {
				t.Fatalf("expected new untracked file before %s failure, but none found", tc.name)
			}
		})
	}
}
