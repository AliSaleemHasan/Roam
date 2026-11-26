package agent

import (
	"context"
	"errors"

	"github.com/AliSaleemHasan/roam/internal/config"
)

var errNotImplemented = errors.New("not implemented")

// ACPConfig configures an ACPAdapter instance.
type ACPConfig struct {
	Agent      config.AgentSpec
	MCPServers []MCPServerConfig
}

// ACPAdapter implements AgentProvider over ACP JSON-RPC 2.0 stdio subprocesses.
type ACPAdapter struct {
	cfg ACPConfig
}

var _ AgentProvider = (*ACPAdapter)(nil)

// NewACPAdapter creates a new ACPAdapter for the given configuration.
func NewACPAdapter(cfg ACPConfig) *ACPAdapter {
	return &ACPAdapter{cfg: cfg}
}

func (a *ACPAdapter) StartSession(_ context.Context, _ StartRequest) (*SessionHandle, error) {
	return nil, errNotImplemented
}

func (a *ACPAdapter) SendInput(_ context.Context, _ string, _ Input) error {
	return errNotImplemented
}

func (a *ACPAdapter) Resume(_ context.Context, _ ResumeRequest) (*SessionHandle, error) {
	return nil, errNotImplemented
}

func (a *ACPAdapter) RespondPermission(_ context.Context, _ string, _ PermissionReply) error {
	return errNotImplemented
}

func (a *ACPAdapter) Stop(_ context.Context, _ string) error {
	return errNotImplemented
}
