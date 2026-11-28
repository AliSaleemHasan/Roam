package config

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	configFileName    = "config.yaml"
	agentsFileName    = "agents.yaml"
	providersFileName = "providers.yaml"
	defaultDirName    = ".roam"
)

type AgentsFile struct {
	Agents []AgentSpec `yaml:"agents"`
}

type ProvidersFile struct {
	Providers []ProviderSpec `yaml:"providers"`
}

type agentsFile = AgentsFile
type providersFile = ProvidersFile

func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, defaultDirName), nil
}

func Bootstrap(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("config directory path must not be empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("bootstrap config directory %q: %w", dir, err)
	}
	return nil
}

func LoadDir(dir string) (Bundle, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Bundle{}, nil
		}
		return Bundle{}, fmt.Errorf("stat config directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return Bundle{}, fmt.Errorf("config path %q is not a directory", dir)
	}

	var bundle Bundle

	if err := decodeYAMLFile(dir, configFileName, &bundle.Config); err != nil {
		return Bundle{}, err
	}

	var af agentsFile
	if err := decodeYAMLFile(dir, agentsFileName, &af); err != nil {
		return Bundle{}, err
	}
	if err := validateAgents(af.Agents); err != nil {
		return Bundle{}, err
	}
	bundle.Agents = af.Agents

	var pf providersFile
	if err := decodeYAMLFile(dir, providersFileName, &pf); err != nil {
		return Bundle{}, err
	}
	if err := validateProviders(pf.Providers); err != nil {
		return Bundle{}, err
	}
	bundle.Providers = pf.Providers

	return bundle, nil
}

func decodeYAMLFile(dir, filename string, dst any) error {
	path := filepath.Join(dir, filename)
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open %s: %w", filename, err)
	}
	defer f.Close()

	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("parse %s: %w", filename, err)
	}
	return nil
}

func validateAgents(agents []AgentSpec) error {
	seen := make(map[string]struct{}, len(agents))
	for i, agent := range agents {
		id := strings.TrimSpace(agent.ID)
		if id == "" {
			return fmt.Errorf("%s: agent[%d]: missing required field \"id\"", agentsFileName, i)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%s: duplicate agent id %q", agentsFileName, id)
		}
		seen[id] = struct{}{}

		if !agent.Protocol.Valid() {
			return fmt.Errorf("%s: agent %q: unsupported protocol %q (supported: %s, %s)", agentsFileName, id, agent.Protocol, ProtocolACP, ProtocolPTY)
		}
		if strings.TrimSpace(agent.Command) == "" {
			return fmt.Errorf("%s: agent %q: missing required field \"command\"", agentsFileName, id)
		}
		if agent.PromptRegex != "" {
			if _, err := regexp.Compile(agent.PromptRegex); err != nil {
				return fmt.Errorf("%s: agent %q: invalid prompt_regex: %w", agentsFileName, id, err)
			}
		}
		for _, envName := range agent.EnvAllowlist {
			if !isValidEnvVarName(envName) || looksLikeInlineSecret(envName) {
				return fmt.Errorf("%s: agent %q: invalid env_allowlist entry (must be an environment variable name, not an inline secret or assignment)", agentsFileName, id)
			}
		}
	}
	return nil
}

func validateProviders(providers []ProviderSpec) error {
	seen := make(map[string]struct{}, len(providers))
	for i, provider := range providers {
		id := strings.TrimSpace(provider.ID)
		if id == "" {
			return fmt.Errorf("%s: provider[%d]: missing required field \"id\"", providersFileName, i)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%s: duplicate provider id %q", providersFileName, id)
		}
		seen[id] = struct{}{}

		baseURL := strings.TrimSpace(provider.BaseURL)
		if baseURL == "" {
			return fmt.Errorf("%s: provider %q: missing required field \"base_url\"", providersFileName, id)
		}
		u, err := url.Parse(baseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s: provider %q: invalid base_url %q", providersFileName, id, provider.BaseURL)
		}
		if provider.APIKeyEnv != "" {
			if !isValidEnvVarName(provider.APIKeyEnv) || looksLikeInlineSecret(provider.APIKeyEnv) {
				return fmt.Errorf("%s: provider %q: invalid api_key_env (must be an environment variable name, not an inline secret)", providersFileName, id)
			}
		}
		if provider.KeychainKey != "" {
			if strings.ContainsAny(provider.KeychainKey, "= \t\r\n") || looksLikeInlineSecret(provider.KeychainKey) {
				return fmt.Errorf("%s: provider %q: invalid keychain_key (must be a keychain entry name, not an inline secret)", providersFileName, id)
			}
		}
	}
	return nil
}
