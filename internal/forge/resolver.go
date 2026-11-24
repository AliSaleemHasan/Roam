package forge

import (
	"context"
	"strings"
	"time"
)

type ResolveConfig = GoSCMConfig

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
		return NewGoSCMDriver(cfg)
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

	return NewGoSCMDriver(cfg)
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
