package agent_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	acpModelHelperEnvKey  = "GO_WANT_ACP_MODEL_HELPER"
	acpModelHelperLogEnv  = "ACP_MODEL_HELPER_LOG_FILE"
)

type recordedRPCRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func TestACPModelHelperProcess(t *testing.T) {
	if os.Getenv(acpModelHelperEnvKey) != "1" {
		return
	}

	logPath := os.Getenv(acpModelHelperLogEnv)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(2)
	}
	defer logFile.Close()

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)

	writeResult := func(id json.RawMessage, result any) error {
		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"result":  result,
		})
		if err != nil {
			return err
		}
		payload = append(payload, '\n')
		_, err = os.Stdout.Write(payload)
		return err
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		_, _ = logFile.WriteString(line + "\n")
		_ = logFile.Sync()

		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			os.Exit(3)
		}

		switch req.Method {
		case "initialize":
			if err := writeResult(req.ID, map[string]any{
				"protocolVersion": 1,
				"agentCapabilities": map[string]any{
					"loadSession": false,
				},
			}); err != nil {
				os.Exit(4)
			}
		case "session/new":
			if err := writeResult(req.ID, map[string]any{
				"sessionId": "acp-model-sess-1",
				"models": map[string]any{
					"currentModelId": "claude-sonnet-4-5",
					"availableModels": []map[string]any{
						{"modelId": "claude-sonnet-4-5", "name": "Claude Sonnet 4.5"},
						{"modelId": "claude-opus-4-1", "name": "Claude Opus 4.1"},
					},
				},
			}); err != nil {
				os.Exit(5)
			}
		case "session/set_model":
			if err := writeResult(req.ID, map[string]any{}); err != nil {
				os.Exit(6)
			}
		}
	}

	os.Exit(0)
}

func newModelTestACPAdapter(t *testing.T, logPath string) *agent.ACPAdapter {
	t.Helper()
	t.Setenv(acpModelHelperEnvKey, "1")
	t.Setenv(acpModelHelperLogEnv, logPath)

	return agent.NewACPAdapter(agent.ACPConfig{
		Agent: config.AgentSpec{
			ID:       "fake-acp-model",
			Protocol: config.ProtocolACP,
			Command:  os.Args[0],
			Args:     []string{"-test.run=^TestACPModelHelperProcess$"},
			EnvAllowlist: []string{
				acpModelHelperEnvKey,
				acpModelHelperLogEnv,
			},
		},
	})
}

func readRecordedRequests(t *testing.T, logPath string) []recordedRPCRequest {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read recorded RPC log %q: %v", logPath, err)
	}
	var reqs []recordedRPCRequest
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var req recordedRPCRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			t.Fatalf("unmarshal recorded RPC line %q: %v", line, err)
		}
		reqs = append(reqs, req)
	}
	return reqs
}

func TestACPAdapter_StartSessionSendsSetModelWhenModelIDProvided(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logPath := filepath.Join(t.TempDir(), "rpc.log")
	adapter := newModelTestACPAdapter(t, logPath)

	handle, err := adapter.StartSession(ctx, agent.StartRequest{
		SessionID: "sess-with-model",
		WorkDir:   t.TempDir(),
		ModelID:   "claude-opus-4-1",
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if err := adapter.Stop(ctx, handle.SessionID); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	reqs := readRecordedRequests(t, logPath)
	var setModelReq *recordedRPCRequest
	for i := range reqs {
		if reqs[i].Method == "session/set_model" {
			setModelReq = &reqs[i]
			break
		}
	}
	if setModelReq == nil {
		t.Fatalf("expected session/set_model RPC after session/new, got methods: %+v", reqs)
	}

	var params struct {
		SessionID string `json:"sessionId"`
		ModelID   string `json:"modelId"`
	}
	if err := json.Unmarshal(setModelReq.Params, &params); err != nil {
		t.Fatalf("unmarshal session/set_model params: %v", err)
	}
	if params.SessionID != "acp-model-sess-1" {
		t.Errorf("session/set_model sessionId = %q, want %q", params.SessionID, "acp-model-sess-1")
	}
	if params.ModelID != "claude-opus-4-1" {
		t.Errorf("session/set_model modelId = %q, want %q", params.ModelID, "claude-opus-4-1")
	}
}

func TestACPAdapter_StartSessionSkipsSetModelWhenModelIDEmpty(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logPath := filepath.Join(t.TempDir(), "rpc.log")
	adapter := newModelTestACPAdapter(t, logPath)

	handle, err := adapter.StartSession(ctx, agent.StartRequest{
		SessionID: "sess-no-model",
		WorkDir:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if err := adapter.Stop(ctx, handle.SessionID); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	reqs := readRecordedRequests(t, logPath)
	for _, req := range reqs {
		if req.Method == "session/set_model" {
			t.Fatalf("unexpected session/set_model RPC when req.ModelID is empty: %s", string(req.Params))
		}
	}
}
