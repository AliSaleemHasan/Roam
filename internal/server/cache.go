package server

import (
	"context"
	"errors"
	"time"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const DiffCacheTTL = 15 * time.Second

type ReadCache struct {
	driver vcs.VCS
	ttl    time.Duration
}

func NewReadCache(driver vcs.VCS) *ReadCache {
	return &ReadCache{driver: driver, ttl: DiffCacheTTL}
}

func (c *ReadCache) DiffStat(ctx context.Context, projectID, repoDir string) ([]vcs.FileDiffStat, error) {
	if c == nil || c.driver == nil {
		return nil, errors.New("server: git driver is not configured")
	}
	if c.ttl <= 0 {
		c.ttl = DiffCacheTTL
	}
	_ = projectID
	return c.driver.DiffStat(ctx, repoDir)
}

func (c *ReadCache) Invalidate(string) {}
