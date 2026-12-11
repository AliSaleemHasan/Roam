package runner

import (
	"context"
	"errors"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

const schemaVersion = "1"

var (
	ErrUnknownAgent = errors.New("unknown agent")
	ErrUnknownModel = errors.New("unknown model")
	ErrTimeout      = errors.New("timeout")
)

type PermissionMode string

const (
	PermissionModeDeny  PermissionMode = "deny"
	PermissionModeAllow PermissionMode = "allow"
)

type Scanner interface {
	Scan(ctx context.Context, workspaceRoots []string) (discovery.Result, error)
}

type DiscoverOptions struct {
	ConfigDir string  `json:"config_dir"`
	Scanner   Scanner `json:"-"`
}

type DiscoverResponse struct {
	SchemaVersion string         `json:"schema_version"`
	Agents        []AgentView    `json:"agents"`
	Providers     []ProviderView `json:"providers"`
}

type AgentView struct {
	ID       string          `json:"id"`
	Protocol config.Protocol `json:"protocol"`
	Command  string          `json:"command"`
	Args     []string        `json:"args"`
	Models   []string        `json:"models"`
}

type ProviderView struct {
	ID      string   `json:"id"`
	BaseURL string   `json:"base_url"`
	Models  []string `json:"models"`
}

type RunRequest struct {
	ConfigDir      string              `json:"config_dir"`
	AgentID        string              `json:"agent_id"`
	ModelID        string              `json:"model_id"`
	WorkDir        string              `json:"work_dir"`
	Prompt         string              `json:"prompt"`
	Timeout        time.Duration       `json:"timeout"`
	PermissionMode PermissionMode      `json:"permission_mode"`
	Scanner        Scanner             `json:"-"`
	Provider       agent.AgentProvider `json:"-"`
}

type RunResponse struct {
	SchemaVersion string `json:"schema_version"`
	Status        string `json:"status"`
	Agent         string `json:"agent"`
	Model         string `json:"model"`
	Output        string `json:"output"`
}
