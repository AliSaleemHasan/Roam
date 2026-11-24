package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
)

type stubKeychain struct {
	entries map[string]string
	err     error
}

func (s *stubKeychain) Get(key string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if val, ok := s.entries[key]; ok {
		return val, nil
	}
	return "", config.ErrSecretNotFound
}

func TestSecretVaultResolveAndActiveSecrets(t *testing.T) {
	t.Setenv("ROAM_TEST_OPENAI_KEY", "sk-env-openai-fallback")
	t.Setenv("ROAM_TEST_ANTHROPIC_KEY", "sk-env-anthropic-only")

	kc := &stubKeychain{
		entries: map[string]string{
			"roam-openai": "sk-keychain-openai-primary",
		},
	}

	vault := config.NewSecretVault(kc)

	// Keychain takes precedence over env var when both are configured.
	gotOpenAI, err := vault.ResolveProviderKey(config.ProviderSpec{
		ID:          "openai",
		BaseURL:     "https://api.openai.com/v1",
		KeychainKey: "roam-openai",
		APIKeyEnv:   "ROAM_TEST_OPENAI_KEY",
	})
	if err != nil {
		t.Fatalf("ResolveProviderKey(openai) unexpected error: %v", err)
	}
	if gotOpenAI != "sk-keychain-openai-primary" {
		t.Fatalf("ResolveProviderKey(openai) = %q, want %q", gotOpenAI, "sk-keychain-openai-primary")
	}

	// Missing keychain entry falls back to configured environment variable.
	gotAnthropic, err := vault.ResolveProviderKey(config.ProviderSpec{
		ID:          "anthropic",
		BaseURL:     "https://api.anthropic.com/v1",
		KeychainKey: "roam-anthropic-missing",
		APIKeyEnv:   "ROAM_TEST_ANTHROPIC_KEY",
	})
	if err != nil {
		t.Fatalf("ResolveProviderKey(anthropic) unexpected error: %v", err)
	}
	if gotAnthropic != "sk-env-anthropic-only" {
		t.Fatalf("ResolveProviderKey(anthropic) = %q, want %q", gotAnthropic, "sk-env-anthropic-only")
	}

	// Re-resolving the same secret should not duplicate entries in ActiveSecrets.
	if _, err := vault.ResolveProviderKey(config.ProviderSpec{
		ID:          "openai",
		BaseURL:     "https://api.openai.com/v1",
		KeychainKey: "roam-openai",
	}); err != nil {
		t.Fatalf("second ResolveProviderKey(openai) unexpected error: %v", err)
	}

	// Provider with neither keychain entry nor env var returns ErrSecretNotFound.
	_, err = vault.ResolveProviderKey(config.ProviderSpec{
		ID:          "unconfigured",
		BaseURL:     "https://api.example.com/v1",
		KeychainKey: "roam-does-not-exist",
		APIKeyEnv:   "ROAM_TEST_UNSET_KEY",
	})
	if !errors.Is(err, config.ErrSecretNotFound) {
		t.Fatalf("ResolveProviderKey(unconfigured) err = %v, want errors.Is(_, ErrSecretNotFound)", err)
	}

	// ActiveSecrets returns deduplicated resolved secret strings for logger redaction.
	active := vault.ActiveSecrets()
	slices.Sort(active)
	want := []string{"sk-env-anthropic-only", "sk-keychain-openai-primary"}
	if !slices.Equal(active, want) {
		t.Fatalf("ActiveSecrets() = %v, want %v", active, want)
	}
}

func TestValidateWorkspacePathAllowed(t *testing.T) {
	base := t.TempDir()
	realRoot := filepath.Join(base, "workspaces")
	nested := filepath.Join(realRoot, "team", "app")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	// Simulate an allowed root configured via a symlink (e.g. /var -> /private/var).
	symlinkRoot := filepath.Join(base, "workspaces-link")
	if err := os.Symlink(realRoot, symlinkRoot); err != nil {
		t.Fatalf("symlink root: %v", err)
	}

	canonicalRoot, err := filepath.EvalSymlinks(realRoot)
	if err != nil {
		t.Fatalf("EvalSymlinks(realRoot): %v", err)
	}

	tests := []struct {
		name   string
		roots  []string
		target string
		want   string
	}{
		{
			name:   "root directory itself",
			roots:  []string{realRoot},
			target: realRoot,
			want:   canonicalRoot,
		},
		{
			name:   "existing nested directory",
			roots:  []string{realRoot},
			target: nested,
			want:   filepath.Join(canonicalRoot, "team", "app"),
		},
		{
			name:   "not-yet-created direct child project",
			roots:  []string{realRoot},
			target: filepath.Join(realRoot, "brand-new-project"),
			want:   filepath.Join(canonicalRoot, "brand-new-project"),
		},
		{
			name:   "not-yet-created multi-level nested project",
			roots:  []string{realRoot},
			target: filepath.Join(realRoot, "new-org", "new-repo", "sub"),
			want:   filepath.Join(canonicalRoot, "new-org", "new-repo", "sub"),
		},
		{
			name:   "symlinked root with new child project",
			roots:  []string{symlinkRoot},
			target: filepath.Join(symlinkRoot, "via-link-project"),
			want:   filepath.Join(canonicalRoot, "via-link-project"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.ValidateWorkspacePath(tc.roots, tc.target)
			if err != nil {
				t.Fatalf("ValidateWorkspacePath(%v, %q) unexpected error: %v", tc.roots, tc.target, err)
			}
			if got != tc.want {
				t.Fatalf("ValidateWorkspacePath(%v, %q) = %q, want %q", tc.roots, tc.target, got, tc.want)
			}
		})
	}
}

func TestValidateWorkspacePathRejected(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "work")
	siblingPrefix := filepath.Join(base, "work-outside")
	outside := filepath.Join(base, "outside")

	for _, dir := range []string{
		filepath.Join(root, "sub"),
		siblingPrefix,
		filepath.Join(outside, "secret-repo"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
	}

	escapeLink := filepath.Join(root, "escape-link")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Fatalf("symlink escapeLink: %v", err)
	}

	tests := []struct {
		name   string
		roots  []string
		target string
	}{
		{
			name:   "parent traversal to existing outside dir",
			roots:  []string{root},
			target: filepath.Join(root, "..", "outside"),
		},
		{
			name:   "parent traversal to not-yet-created outside dir",
			roots:  []string{root},
			target: filepath.Join(root, "sub", "..", "..", "outside", "new-project"),
		},
		{
			name:   "sibling directory sharing root prefix",
			roots:  []string{root},
			target: filepath.Join(siblingPrefix, "project"),
		},
		{
			name:   "symlink pointing outside root",
			roots:  []string{root},
			target: escapeLink,
		},
		{
			name:   "existing child through escaping symlink",
			roots:  []string{root},
			target: filepath.Join(escapeLink, "secret-repo"),
		},
		{
			name:   "not-yet-created child through escaping symlink",
			roots:  []string{root},
			target: filepath.Join(escapeLink, "brand-new-escape"),
		},
		{
			name:   "empty workspace roots",
			roots:  nil,
			target: filepath.Join(root, "sub"),
		},
		{
			name:   "empty target path",
			roots:  []string{root},
			target: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.ValidateWorkspacePath(tc.roots, tc.target)
			if err == nil {
				t.Fatalf("ValidateWorkspacePath(%v, %q) = %q, expected error", tc.roots, tc.target, got)
			}
		})
	}
}

func TestLoadDirRejectsInlinePlaintextSecrets(t *testing.T) {
	tests := []struct {
		name        string
		file        string
		content     string
		wantErrSubs []string
	}{
		{
			name: "inline secret value in provider api_key_env",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    api_key_env: sk-live-secret1234567890
`,
			wantErrSubs: []string{"providers.yaml", "api_key_env"},
		},
		{
			name: "inline secret token in provider keychain_key",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    keychain_key: sk-live-secret1234567890
`,
			wantErrSubs: []string{"providers.yaml", "keychain_key"},
		},
		{
			name: "inline secret assignment in agent env_allowlist",
			file: "agents.yaml",
			content: `
agents:
  - id: claude
    protocol: acp
    command: claude
    env_allowlist:
      - ANTHROPIC_API_KEY=sk-ant-inline-secret
`,
			wantErrSubs: []string{"agents.yaml", "env_allowlist"},
		},
		{
			name: "explicit inline api_key field in providers.yaml",
			file: "providers.yaml",
			content: `
providers:
  - id: openai
    base_url: https://api.openai.com/v1
    api_key: sk-live-inline-secret
`,
			wantErrSubs: []string{"providers.yaml", "api_key"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write fixture %s: %v", tc.file, err)
			}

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
