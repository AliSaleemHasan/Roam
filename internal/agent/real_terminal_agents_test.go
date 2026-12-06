package agent_test

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
)

func TestPTYAdapter_RealGrokEmitsVisibleFrameAndResponds(t *testing.T) {
	grokPath, err := exec.LookPath("grok")
	if err != nil {
		t.Skip("grok not on PATH")
	}
	model := discoverGrokModel(t, grokPath)
	t.Setenv("TERM", "xterm-256color")

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	ptyAdapter := agent.NewPTYAdapter(agent.PTYConfig{
		Agent: config.AgentSpec{
			ID:       "grok",
			Protocol: config.ProtocolPTY,
			Command:  grokPath,
		},
		StripANSI: false,
	})
	handle, err := ptyAdapter.StartSession(ctx, agent.StartRequest{
		SessionID: "grok-real-terminal",
		WorkDir:   t.TempDir(),
		ModelID:   model,
	})
	if err != nil {
		t.Fatalf("StartSession grok --model %s: %v", model, err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer stopCancel()
		_ = ptyAdapter.Stop(stopCtx, handle.SessionID)
	})

	var mu sync.Mutex
	var raw strings.Builder
	go func() {
		for ev := range handle.Events {
			if ev.Type == agent.EventChunk && ev.Chunk != nil {
				mu.Lock()
				raw.WriteString(ev.Chunk.Text)
				mu.Unlock()
			}
		}
	}()
	snap := func() string {
		mu.Lock()
		defer mu.Unlock()
		return raw.String()
	}

	var problems []string
	screenDeadline := time.Now().Add(10 * time.Second)
	for {
		if strings.Contains(visibleTerminal(snap()), "Grok Build") {
			break
		}
		if time.Now().After(screenDeadline) || ctx.Err() != nil {
			problems = append(problems, "grok PTY produced no visible \"Grok Build\" frame (0×0 blank terminal); visible="+truncateTerminal(visibleTerminal(snap())))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	respWait := 15 * time.Second
	if len(problems) > 0 {
		respWait = 4 * time.Second
	}
	before := len(snap())
	if err := ptyAdapter.SendInput(ctx, handle.SessionID, agent.Input{Text: "ping from roam"}); err != nil {
		problems = append(problems, "SendInput: "+err.Error())
	} else if !grokAcceptedPrompt(snap, before, respWait) {
		problems = append(problems, "grok did not respond to submitted input (prompt was not submitted with CR); visible="+truncateTerminal(visibleTerminal(snap())))
	}

	if len(problems) > 0 {
		t.Fatalf("real grok terminal behavior is missing:\n- %s", strings.Join(problems, "\n- "))
	}
}

func TestACPAdapter_RealAgyStartsAndAcceptsInput(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skip("agy not on PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	acpAdapter := agent.NewACPAdapter(agent.ACPConfig{
		Agent: config.AgentSpec{
			ID:       "agy",
			Protocol: config.ProtocolACP,
			Command:  agyPath,
			Args:     []string{"acp"},
		},
	})
	handle, err := acpAdapter.StartSession(ctx, agent.StartRequest{
		SessionID: "agy-real-terminal",
		WorkDir:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf("StartSession agy acp: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer stopCancel()
		_ = acpAdapter.Stop(stopCtx, handle.SessionID)
	})
	if handle.NativeSessionID == "" {
		t.Fatal("agy acp started without a native session id")
	}

	var mu sync.Mutex
	var text strings.Builder
	var permErr error
	go func() {
		for ev := range handle.Events {
			switch ev.Type {
			case agent.EventChunk:
				if ev.Chunk != nil && ev.Chunk.Text != "" {
					mu.Lock()
					text.WriteString(ev.Chunk.Text)
					mu.Unlock()
				}
			case agent.EventPermission:
				if ev.Permission == nil {
					continue
				}
				err := acpAdapter.RespondPermission(ctx, handle.SessionID, agent.PermissionReply{
					PermissionID: ev.Permission.ID,
					Decision:     agent.PermissionAllow,
				})
				if err != nil {
					mu.Lock()
					if permErr == nil {
						permErr = err
					}
					mu.Unlock()
				}
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		errCh <- acpAdapter.SendInput(ctx, handle.SessionID, agent.Input{Text: "Reply with only the word hi."})
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("agy SendInput: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("agy did not accept input before timeout: %v", ctx.Err())
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		got := strings.TrimSpace(text.String())
		gotPerm := permErr
		mu.Unlock()
		if got != "" {
			return
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			if gotPerm != nil {
				t.Fatalf("agy accepted the prompt but permission relay failed: %v", gotPerm)
			}
			t.Fatal("agy SendInput returned without any agent text")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func discoverGrokModel(t *testing.T, bin string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "models")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("grok models: %v\n%s", err, out)
	}
	text := string(out)
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, "Default model:")
		if !ok {
			continue
		}
		model := strings.TrimSpace(rest)
		if model != "" {
			return model
		}
	}
	for _, field := range strings.Fields(text) {
		field = strings.Trim(field, "*")
		if strings.HasPrefix(field, "grok-") {
			return field
		}
	}
	t.Fatalf("grok models returned no model id:\n%s", text)
	return ""
}

var (
	terminalCSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	terminalOSC = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
)

func visibleTerminal(raw string) string {
	raw = terminalOSC.ReplaceAllString(raw, "")
	raw = terminalCSI.ReplaceAllString(raw, "")
	return strings.ReplaceAll(raw, "\x1b", "")
}

func grokAcceptedPrompt(snap func() string, before int, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	markers := []string{"Waiting for response", "Worked for", "Responding", "Thinking", "Thought"}
	for {
		full := snap()
		if before > len(full) {
			before = 0
		}
		visible := visibleTerminal(full[before:])
		for _, marker := range markers {
			if strings.Contains(visible, marker) {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func truncateTerminal(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		return s[:240] + "..."
	}
	if s == "" {
		return `""`
	}
	return s
}
