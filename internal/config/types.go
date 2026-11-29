package config

type Protocol string

const (
	ProtocolACP Protocol = "acp"
	ProtocolPTY Protocol = "pty"
)

func (p Protocol) Valid() bool {
	return p == ProtocolACP || p == ProtocolPTY
}

type Bundle struct {
	Config    Config
	Agents    []AgentSpec
	Providers []ProviderSpec
}

type Config struct {
	WorkspaceRoots []string `yaml:"workspace_roots"`
	Defaults       Defaults `yaml:"defaults"`
}

type Defaults struct {
	AgentID    string `yaml:"agent_id"`
	ProviderID string `yaml:"provider_id"`
	ModelID    string `yaml:"model_id"`
}

type AgentSpec struct {
	ID           string   `yaml:"id"`
	Protocol     Protocol `yaml:"protocol"`
	Command      string   `yaml:"command"`
	Args         []string `yaml:"args"`
	EnvAllowlist []string `yaml:"env_allowlist"`
	PromptRegex  string   `yaml:"prompt_regex"`
	Models       []string `yaml:"models"`
}

type ProviderSpec struct {
	ID            string   `yaml:"id"`
	BaseURL       string   `yaml:"base_url"`
	APIKeyEnv     string   `yaml:"api_key_env"`
	KeychainKey   string   `yaml:"keychain_key"`
	Models        []string `yaml:"models"`
	SupportsAudio bool     `yaml:"supports_audio"`
}
