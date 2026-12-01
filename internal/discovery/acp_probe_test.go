package discovery_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

const (
	acpProbeHelperEnvKey  = "GO_WANT_ACP_PROBE_HELPER"
	acpProbeHelperModeEnv = "ACP_PROBE_HELPER_MODE"
	acpProbeHelperPIDEnv  = "ACP_PROBE_HELPER_PID_FILE"
)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func writeFakeACPExecutable(t *testing.T, name, mode, pidFile string) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), name)
	script := fmt.Sprintf(
		"#!/bin/sh\n%s=1 %s=%s %s=%s exec %s -test.run=^TestACPProbeHelperProcess$\n",
		acpProbeHelperEnvKey,
		acpProbeHelperModeEnv, shellQuote(mode),
		acpProbeHelperPIDEnv, shellQuote(pidFile),
		shellQuote(os.Args[0]),
	)
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ACP script %q: %v", binPath, err)
	}
	return binPath
}

func closedLocalBaseURL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate closed port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return "http://" + addr + "/v1"
}

func TestACPProbeHelperProcess(t *testing.T) {
	if os.Getenv(acpProbeHelperEnvKey) != "1" {
		return
	}

	if pidFile := os.Getenv(acpProbeHelperPIDEnv); pidFile != "" {
		_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}

	mode := os.Getenv(acpProbeHelperModeEnv)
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
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			os.Exit(2)
		}

		switch req.Method {
		case "initialize":
			if err := writeResult(req.ID, map[string]any{
				"protocolVersion": 1,
				"agentCapabilities": map[string]any{
					"loadSession": false,
				},
			}); err != nil {
				os.Exit(3)
			}
		case "session/new":
			result := map[string]any{
				"sessionId": "probe-session-" + mode,
			}
			if mode == "models" {
				result["models"] = map[string]any{
					"currentModelId": "claude-sonnet-4-5",
					"availableModels": []map[string]any{
						{"modelId": "claude-sonnet-4-5", "name": "Claude Sonnet 4.5"},
						{"modelId": "claude-opus-4-1", "name": "Claude Opus 4.1"},
						{"modelId": "claude-haiku-3-5", "name": "Claude Haiku 3.5"},
					},
				}
			}
			if err := writeResult(req.ID, result); err != nil {
				os.Exit(4)
			}
		}
	}

	os.Exit(0)
}

func TestScannerProbesACPAgentModelsAndTerminatesSubprocess(t *testing.T) {
	claudePIDFile := filepath.Join(t.TempDir(), "claude.pid")
	claudeBin := writeFakeACPExecutable(t, "claude", "models", claudePIDFile)
	codexBin := writeFakeACPExecutable(t, "codex", "no-models", "")

	closedURL := closedLocalBaseURL(t)
	scanner := discovery.NewScanner(discovery.Options{
		LookPath: func(file string) (string, error) {
			switch file {
			case "claude":
				return claudeBin, nil
			case "codex":
				return codexBin, nil
			default:
				return "", exec.ErrNotFound
			}
		},
		OllamaBaseURL:   closedURL,
		LMStudioBaseURL: closedURL,
		ForgeAuthChecker: func(context.Context, string) (bool, error) {
			return false, nil
		},
		ProbeTimeout: 2 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	got, err := scanner.Scan(ctx, nil)
	if err != nil {
		t.Fatalf("Scan() unexpected error: %v", err)
	}

	agentsByID := make(map[string]config.AgentSpec, len(got.Agents))
	for _, a := range got.Agents {
		agentsByID[a.ID] = a
	}

	claudeSpec, ok := agentsByID["claude"]
	if !ok {
		t.Fatalf("missing discovered claude agent in %+v", got.Agents)
	}
	wantClaudeModels := []string{"claude-sonnet-4-5", "claude-opus-4-1", "claude-haiku-3-5"}
	if !reflect.DeepEqual(claudeSpec.Models, wantClaudeModels) {
		t.Fatalf("claude Models = %v, want %v", claudeSpec.Models, wantClaudeModels)
	}

	codexSpec, ok := agentsByID["codex"]
	if !ok {
		t.Fatalf("missing discovered codex agent in %+v", got.Agents)
	}
	if len(codexSpec.Models) != 0 {
		t.Fatalf("codex Models = %v, want empty slice with no synthetic default", codexSpec.Models)
	}

	pidBytes, err := os.ReadFile(claudePIDFile)
	if err != nil {
		t.Fatalf("expected fake claude probe subprocess to have run and written PID file: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil {
		t.Fatalf("parse probe PID %q: %v", string(pidBytes), err)
	}

	deadline := time.Now().Add(time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("ACP probe subprocess pid %d is still alive after Scan() returned", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestMergeBundleRefreshesDiscoveredModelsPreservingOverridesAndOfflineEntries(t *testing.T) {
	user := config.Bundle{
		Agents: []config.AgentSpec{
			{
				ID:           "claude",
				Protocol:     config.ProtocolACP,
				Command:      "/custom/bin/claude",
				Args:         []string{"--custom-flag"},
				EnvAllowlist: []string{"ANTHROPIC_API_KEY"},
				Models:       []string{"claude-3-5-sonnet"},
			},
			{
				ID:       "codex",
				Protocol: config.ProtocolACP,
				Command:  "/usr/bin/codex",
				Models:   []string{"o3-mini"},
			},
		},
		Providers: []config.ProviderSpec{
			{
				ID:            "ollama",
				BaseURL:       "http://localhost:11434/v1/",
				APIKeyEnv:     "OLLAMA_API_KEY",
				SupportsAudio: true,
				Models:        []string{"stale-ollama-model"},
			},
			{
				ID:      "lmstudio",
				BaseURL: "http://10.0.0.5:1234/v1",
				Models:  []string{"remote-pinned-model"},
			},
			{
				ID:      "local-vllm",
				BaseURL: "http://localhost:8000/v1",
				Models:  []string{"saved-vllm-model"},
			},
		},
	}

	discovered := discovery.Result{
		Agents: []config.AgentSpec{
			{
				ID:       "claude",
				Protocol: config.ProtocolACP,
				Command:  "/usr/bin/claude",
				Args:     []string{"--acp"},
				Models:   []string{"claude-sonnet-4-5", "claude-opus-4-1"},
			},
			{
				ID:       "codex",
				Protocol: config.ProtocolACP,
				Command:  "/usr/bin/codex",
				Models:   nil,
			},
		},
		Providers: []config.ProviderSpec{
			{
				ID:      "ollama",
				BaseURL: "http://localhost:11434/v1",
				Models:  []string{"qwen2.5-coder:32b", "llama3.2:latest"},
			},
			{
				ID:      "lmstudio",
				BaseURL: "http://localhost:1234/v1",
				Models:  []string{"local-lmstudio-model"},
			},
			{
				ID:      "local-vllm",
				BaseURL: "http://localhost:8000/v1",
				Models:  []string{},
			},
		},
	}

	merged := discovery.MergeBundle(user, discovered)

	// Mutate inputs after MergeBundle to verify Models slices are not aliased.
	discovered.Agents[0].Models[0] = "mutated-discovered-agent"
	user.Agents[1].Models[0] = "mutated-user-agent"
	discovered.Providers[0].Models[0] = "mutated-discovered-provider"

	agentsByID := make(map[string]config.AgentSpec, len(merged.Agents))
	for _, a := range merged.Agents {
		agentsByID[a.ID] = a
	}

	wantClaude := config.AgentSpec{
		ID:           "claude",
		Protocol:     config.ProtocolACP,
		Command:      "/custom/bin/claude",
		Args:         []string{"--custom-flag"},
		EnvAllowlist: []string{"ANTHROPIC_API_KEY"},
		Models:       []string{"claude-sonnet-4-5", "claude-opus-4-1"},
	}
	if !reflect.DeepEqual(agentsByID["claude"], wantClaude) {
		t.Errorf("merged claude mismatch:\ngot:  %+v\nwant: %+v", agentsByID["claude"], wantClaude)
	}

	wantCodex := config.AgentSpec{
		ID:       "codex",
		Protocol: config.ProtocolACP,
		Command:  "/usr/bin/codex",
		Models:   []string{"o3-mini"},
	}
	if !reflect.DeepEqual(agentsByID["codex"], wantCodex) {
		t.Errorf("offline codex should retain saved models:\ngot:  %+v\nwant: %+v", agentsByID["codex"], wantCodex)
	}

	providersByID := make(map[string]config.ProviderSpec, len(merged.Providers))
	for _, p := range merged.Providers {
		providersByID[p.ID] = p
	}

	wantOllama := config.ProviderSpec{
		ID:            "ollama",
		BaseURL:       "http://localhost:11434/v1/",
		APIKeyEnv:     "OLLAMA_API_KEY",
		SupportsAudio: true,
		Models:        []string{"qwen2.5-coder:32b", "llama3.2:latest"},
	}
	if !reflect.DeepEqual(providersByID["ollama"], wantOllama) {
		t.Errorf("merged ollama mismatch:\ngot:  %+v\nwant: %+v", providersByID["ollama"], wantOllama)
	}

	wantLMStudio := config.ProviderSpec{
		ID:      "lmstudio",
		BaseURL: "http://10.0.0.5:1234/v1",
		Models:  []string{"remote-pinned-model"},
	}
	if !reflect.DeepEqual(providersByID["lmstudio"], wantLMStudio) {
		t.Errorf("mismatched BaseURL provider should keep user models:\ngot:  %+v\nwant: %+v", providersByID["lmstudio"], wantLMStudio)
	}

	wantVLLM := config.ProviderSpec{
		ID:      "local-vllm",
		BaseURL: "http://localhost:8000/v1",
		Models:  []string{"saved-vllm-model"},
	}
	if !reflect.DeepEqual(providersByID["local-vllm"], wantVLLM) {
		t.Errorf("offline provider with empty discovered models should retain saved models:\ngot:  %+v\nwant: %+v", providersByID["local-vllm"], wantVLLM)
	}
}
