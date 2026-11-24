package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
)

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}
}

func TestLoadDirValidConfigs(t *testing.T) {
	dir := t.TempDir()

	writeFixture(t, dir, "config.yaml", `
workspace_roots:
  - /home/dev/code
  - /home/dev/work
defaults:
  agent_id: claude
  provider_id: openai
  model_id: gpt-4.1
`)

	writeFixture(t, dir, "agents.yaml", `
agents:
  - id: claude
    protocol: acp
    command: claude
    args:
      - --acp
    env_allowlist:
      - ANTHROPIC_API_KEY
  - id: aider
    protocol: pty
    command: aider
    args:
      - --no-auto-commits
    env_allowlist:
      - OPENAI_API_KEY
      - TERM
    prompt_regex: "^> $"
`)

	writeFixture(t, dir, "providers.yaml", `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    api_key_env: OPENAI_API_KEY
    keychain_key: roam-openai
    models:
      - gpt-4.1
      - gpt-4o-audio-preview
    supports_audio: true
  - id: ollama
    base_url: http://127.0.0.1:11434/v1
    models:
      - qwen2.5-coder:32b
    supports_audio: false
`)

	got, err := config.LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir(%q) unexpected error: %v", dir, err)
	}

	want := config.Bundle{
		Config: config.Config{
			WorkspaceRoots: []string{"/home/dev/code", "/home/dev/work"},
			Defaults: config.Defaults{
				AgentID:    "claude",
				ProviderID: "openai",
				ModelID:    "gpt-4.1",
			},
		},
		Agents: []config.AgentSpec{
			{
				ID:           "claude",
				Protocol:     config.ProtocolACP,
				Command:      "claude",
				Args:         []string{"--acp"},
				EnvAllowlist: []string{"ANTHROPIC_API_KEY"},
			},
			{
				ID:           "aider",
				Protocol:     config.ProtocolPTY,
				Command:      "aider",
				Args:         []string{"--no-auto-commits"},
				EnvAllowlist: []string{"OPENAI_API_KEY", "TERM"},
				PromptRegex:  "^> $",
			},
		},
		Providers: []config.ProviderSpec{
			{
				ID:            "openai",
				BaseURL:       "https://api.openai.com/v1",
				APIKeyEnv:     "OPENAI_API_KEY",
				KeychainKey:   "roam-openai",
				Models:        []string{"gpt-4.1", "gpt-4o-audio-preview"},
				SupportsAudio: true,
			},
			{
				ID:            "ollama",
				BaseURL:       "http://127.0.0.1:11434/v1",
				Models:        []string{"qwen2.5-coder:32b"},
				SupportsAudio: false,
			},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadDir() mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestLoadDirValidationErrors(t *testing.T) {
	tests := []struct {
		name        string
		file        string
		content     string
		wantErrSubs []string
	}{
		{
			name: "unknown field in config.yaml",
			file: "config.yaml",
			content: `
workspace_roots:
  - /home/dev/code
unexpected_setting: true
`,
			wantErrSubs: []string{"config.yaml", "unexpected_setting"},
		},
		{
			name: "unknown field in agents.yaml",
			file: "agents.yaml",
			content: `
agents:
  - id: claude
    protocol: acp
    command: claude
    unknown_flag: 123
`,
			wantErrSubs: []string{"agents.yaml", "unknown_flag"},
		},
		{
			name: "unknown field in providers.yaml",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    api_key: sk-should-not-be-allowed
`,
			wantErrSubs: []string{"providers.yaml", "api_key"},
		},
		{
			name:        "malformed YAML syntax",
			file:        "agents.yaml",
			content:     "agents: [unclosed\n",
			wantErrSubs: []string{"agents.yaml"},
		},
		{
			name: "agent missing required id",
			file: "agents.yaml",
			content: `
agents:
  - protocol: acp
    command: claude
`,
			wantErrSubs: []string{"id"},
		},
		{
			name: "agent missing required command",
			file: "agents.yaml",
			content: `
agents:
  - id: claude
    protocol: acp
`,
			wantErrSubs: []string{"command"},
		},
		{
			name: "agent unsupported protocol",
			file: "agents.yaml",
			content: `
agents:
  - id: custom
    protocol: grpc
    command: custom-cli
`,
			wantErrSubs: []string{"protocol", "grpc"},
		},
		{
			name: "agent invalid prompt_regex",
			file: "agents.yaml",
			content: `
agents:
  - id: aider
    protocol: pty
    command: aider
    prompt_regex: "[unclosed"
`,
			wantErrSubs: []string{"prompt_regex"},
		},
		{
			name: "duplicate agent id",
			file: "agents.yaml",
			content: `
agents:
  - id: claude
    protocol: acp
    command: claude
  - id: claude
    protocol: pty
    command: claude-pty
`,
			wantErrSubs: []string{"duplicate", "claude"},
		},
		{
			name: "provider missing required id",
			file: "providers.yaml",
			content: `
providers:
  - base_url: https://api.openai.com/v1
`,
			wantErrSubs: []string{"id"},
		},
		{
			name: "provider missing required base_url",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
`,
			wantErrSubs: []string{"base_url"},
		},
		{
			name: "duplicate provider id",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
  - id: openai
    base_url: https://proxy.example.com/v1
`,
			wantErrSubs: []string{"duplicate", "openai"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFixture(t, dir, tc.file, tc.content)

			_, err := config.LoadDir(dir)
			if err == nil {
				t.Fatalf("LoadDir() expected error for %s, got nil", tc.name)
			}

			msg := strings.ToLower(err.Error())
			for _, sub := range tc.wantErrSubs {
				if !strings.Contains(msg, strings.ToLower(sub)) {
					t.Errorf("error %q does not contain expected substring %q", err.Error(), sub)
				}
			}
		})
	}
}

func TestLoadDirMissingDirAndPartialFiles(t *testing.T) {
	t.Run("missing directory returns empty defaults", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")

		got, err := config.LoadDir(missing)
		if err != nil {
			t.Fatalf("LoadDir(%q) unexpected error: %v", missing, err)
		}
		if len(got.Config.WorkspaceRoots) != 0 || got.Config.Defaults != (config.Defaults{}) {
			t.Errorf("expected empty Config, got %+v", got.Config)
		}
		if len(got.Agents) != 0 {
			t.Errorf("expected no agents, got %+v", got.Agents)
		}
		if len(got.Providers) != 0 {
			t.Errorf("expected no providers, got %+v", got.Providers)
		}
	})

	t.Run("partial directory loads present files and defaults missing ones", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "config.yaml", `
workspace_roots:
  - /home/dev/repos
`)

		got, err := config.LoadDir(dir)
		if err != nil {
			t.Fatalf("LoadDir(%q) unexpected error: %v", dir, err)
		}
		wantRoots := []string{"/home/dev/repos"}
		if !reflect.DeepEqual(got.Config.WorkspaceRoots, wantRoots) {
			t.Errorf("WorkspaceRoots = %v, want %v", got.Config.WorkspaceRoots, wantRoots)
		}
		if len(got.Agents) != 0 {
			t.Errorf("expected empty Agents when agents.yaml is absent, got %+v", got.Agents)
		}
		if len(got.Providers) != 0 {
			t.Errorf("expected empty Providers when providers.yaml is absent, got %+v", got.Providers)
		}
	})
}

func TestDefaultDirAndBootstrap(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	dir, err := config.DefaultDir()
	if err != nil {
		t.Fatalf("DefaultDir() unexpected error: %v", err)
	}
	wantDir := filepath.Join(tmpHome, ".roam")
	if dir != wantDir {
		t.Fatalf("DefaultDir() = %q, want %q", dir, wantDir)
	}

	if err := config.Bootstrap(dir); err != nil {
		t.Fatalf("Bootstrap(%q) unexpected error: %v", dir, err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("expected bootstrapped dir %q to exist: %v", dir, err)
	}
	if !info.IsDir() {
		t.Fatalf("expected %q to be a directory", dir)
	}

	// Verify Bootstrap is idempotent and does not overwrite existing config files.
	existing := "workspace_roots:\n  - /home/dev/keep\n"
	writeFixture(t, dir, "config.yaml", existing)
	if err := config.Bootstrap(dir); err != nil {
		t.Fatalf("second Bootstrap(%q) unexpected error: %v", dir, err)
	}

	got, err := config.LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir(%q) after Bootstrap unexpected error: %v", dir, err)
	}
	if !reflect.DeepEqual(got.Config.WorkspaceRoots, []string{"/home/dev/keep"}) {
		t.Fatalf("Bootstrap altered existing config.yaml; WorkspaceRoots = %v", got.Config.WorkspaceRoots)
	}
}
