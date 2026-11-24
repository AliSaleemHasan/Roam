package forge

import (
	"context"
	"strings"
	"time"
)

type ResolveConfig struct {
	ForgeType ForgeType
	BaseURL   string
	Token     string
	Timeout   time.Duration
}

type ForgeResolver struct {
	runner CommandRunner
}

func NewForgeResolver(runner CommandRunner) *ForgeResolver {
	if runner == nil {
		runner = execCommandRunner{}
	}
	return &ForgeResolver{runner: runner}
}

func (r *ForgeResolver) Resolve(ctx context.Context, cfg ResolveConfig) (Forge, error) {
	if strings.TrimSpace(cfg.Token) != "" {
		return NewGoSCMDriver(GoSCMConfig{
			ForgeType: cfg.ForgeType,
			BaseURL:   cfg.BaseURL,
			Token:     cfg.Token,
			Timeout:   cfg.Timeout,
		})
	}

	if dialect, ok := dialectForForge(cfg.ForgeType); ok {
		if r.probeCLIAuth(ctx, dialect, cfg.Timeout) {
			return NewCLIDriver(CLIConfig{
				ForgeType: cfg.ForgeType,
				Runner:    r.runner,
				Timeout:   cfg.Timeout,
			})
		}
	}

	return NewGoSCMDriver(GoSCMConfig{
		ForgeType: cfg.ForgeType,
		BaseURL:   cfg.BaseURL,
		Token:     cfg.Token,
		Timeout:   cfg.Timeout,
	})
}

func (r *ForgeResolver) probeCLIAuth(ctx context.Context, dialect cliDialect, timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := r.runner.Run(probeCtx, dialect.binary(), dialect.authCheckArgs()...)
	return err == nil && res.ExitCode == 0
}
