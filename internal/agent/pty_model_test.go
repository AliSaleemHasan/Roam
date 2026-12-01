package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

func runPTYArgProbe(t *testing.T, baseArgs []string, modelID string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	argsCopy := append([]string(nil), baseArgs...)
	adapter := NewPTYAdapter(PTYConfig{
		Agent: config.AgentSpec{
			ID:       "pty-arg-probe",
			Protocol: config.ProtocolPTY,
			Command:  "/bin/sh",
			Args:     argsCopy,
		},
		StripANSI: true,
	})

	handle, err := adapter.StartSession(ctx, StartRequest{
		SessionID: "pty-model-" + t.Name(),
		WorkDir:   t.TempDir(),
		ModelID:   modelID,
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	defer func() {
		_ = adapter.Stop(context.Background(), handle.SessionID)
	}()

	var output strings.Builder
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for PTY probe output; got %q", output.String())
		case ev, ok := <-handle.Events:
			if !ok {
				goto done
			}
			if ev.Type == EventChunk && ev.Chunk != nil {
				output.WriteString(ev.Chunk.Text)
			}
		}
	}

done:
	if !reflect.DeepEqual(argsCopy, baseArgs) {
		t.Errorf("StartSession mutated Agent.Args slice: got %v, want %v", argsCopy, baseArgs)
	}

	for _, line := range strings.Split(output.String(), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "ARGS:") {
			return line
		}
	}
	t.Fatalf("missing ARGS: line in PTY output; got %q", output.String())
	return ""
}

func TestPTYAdapterStartSessionForwardsModelFlag(t *testing.T) {
	const script = `printf "ARGS:%s\n" "$*"`

	tests := []struct {
		name     string
		baseArgs []string
		modelID  string
		wantLine string
	}{
		{
			name:     "forwards --model when ModelID is set",
			baseArgs: []string{"-c", script, "--"},
			modelID:  "grok-4.7",
			wantLine: "ARGS:--model grok-4.7",
		},
		{
			name:     "does not duplicate when --model is already in Agent.Args",
			baseArgs: []string{"-c", script, "--", "--model", "grok-4.6"},
			modelID:  "grok-4.7",
			wantLine: "ARGS:--model grok-4.6",
		},
		{
			name:     "does not duplicate when --model=value is already in Agent.Args",
			baseArgs: []string{"-c", script, "--", "--model=grok-4.6"},
			modelID:  "grok-4.7",
			wantLine: "ARGS:--model=grok-4.6",
		},
		{
			name:     "does not duplicate when -m is already in Agent.Args",
			baseArgs: []string{"-c", script, "--", "-m", "grok-4.6"},
			modelID:  "grok-4.7",
			wantLine: "ARGS:-m grok-4.6",
		},
		{
			name:     "does not add --model when ModelID is empty",
			baseArgs: []string{"-c", script, "--"},
			modelID:  "",
			wantLine: "ARGS:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runPTYArgProbe(t, tc.baseArgs, tc.modelID)
			if got != tc.wantLine {
				t.Errorf("PTY argv line = %q, want %q", got, tc.wantLine)
			}
		})
	}
}
