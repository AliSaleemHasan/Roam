package agent

import (
	"context"
	"errors"

	"github.com/AliSaleemHasan/roam/internal/config"
)

var errPTYNotImplemented = errors.New("not implemented")

// PTYConfig configures a PTYAdapter instance.
type PTYConfig struct {
	Agent     config.AgentSpec
	StripANSI bool
}

// PTYAdapter implements AgentProvider by running configured CLI agents inside a real PTY.
type PTYAdapter struct {
	cfg PTYConfig
}

var _ AgentProvider = (*PTYAdapter)(nil)

// NewPTYAdapter creates a new PTYAdapter for the given configuration.
func NewPTYAdapter(cfg PTYConfig) *PTYAdapter {
	return &PTYAdapter{cfg: cfg}
}

func (a *PTYAdapter) StartSession(ctx context.Context, req StartRequest) (*SessionHandle, error) {
	return nil, errPTYNotImplemented
}

func (a *PTYAdapter) SendInput(ctx context.Context, sessionID string, input Input) error {
	return errPTYNotImplemented
}

func (a *PTYAdapter) Resume(ctx context.Context, req ResumeRequest) (*SessionHandle, error) {
	return nil, errPTYNotImplemented
}

func (a *PTYAdapter) RespondPermission(ctx context.Context, sessionID string, reply PermissionReply) error {
	return errPTYNotImplemented
}

func (a *PTYAdapter) Stop(ctx context.Context, sessionID string) error {
	return errPTYNotImplemented
}
