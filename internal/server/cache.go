package server

import (
	"container/list"
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/vcs"
	"golang.org/x/sync/singleflight"
)

const DiffCacheTTL = 15 * time.Second

const diffCacheEntries = 128

type diffCacheEntry struct {
	id      string
	repoDir string
	stats   []vcs.FileDiffStat
	expires time.Time
}

type ReadCache struct {
	driver vcs.VCS
	ttl    time.Duration
	limit  int

	mu    sync.Mutex
	items map[string]*list.Element
	order *list.List
	gen   map[string]uint64

	group singleflight.Group
}

func NewReadCache(driver vcs.VCS) *ReadCache {
	c := &ReadCache{
		driver: driver,
		ttl:    DiffCacheTTL,
		limit:  diffCacheEntries,
	}
	c.initLocked()
	return c
}

func (c *ReadCache) DiffStat(ctx context.Context, projectID, repoDir string) ([]vcs.FileDiffStat, error) {
	if c == nil || c.driver == nil {
		return nil, errors.New("server: git driver is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if stats, ok := c.get(projectID, repoDir); ok {
		return stats, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	gen := c.generation(projectID)
	v, err, _ := c.group.Do(diffFlightKey(projectID, repoDir, gen), func() (any, error) {
		if stats, ok := c.get(projectID, repoDir); ok {
			return stats, nil
		}
		stats, err := c.driver.DiffStat(context.WithoutCancel(ctx), repoDir)
		if err != nil {
			return nil, err
		}
		cloned := cloneFileDiffStats(stats)
		c.putIfCurrent(projectID, repoDir, gen, cloned)
		return cloned, nil
	})
	if err != nil {
		return nil, err
	}
	stats, _ := v.([]vcs.FileDiffStat)
	return cloneFileDiffStats(stats), nil
}

func diffFlightKey(projectID, repoDir string, gen uint64) string {
	return strconv.FormatUint(gen, 10) + "\x00" + projectID + "\x00" + repoDir
}

func (c *ReadCache) Invalidate(projectID string) {
	if c == nil || projectID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()
	c.deleteLocked(projectID)
	c.gen[projectID]++
}

func (c *ReadCache) initLocked() {
	if c.items == nil {
		c.items = make(map[string]*list.Element)
	}
	if c.order == nil {
		c.order = list.New()
	}
	if c.gen == nil {
		c.gen = make(map[string]uint64)
	}
	if c.ttl <= 0 {
		c.ttl = DiffCacheTTL
	}
	if c.limit <= 0 {
		c.limit = diffCacheEntries
	}
}

func (c *ReadCache) get(projectID, repoDir string) ([]vcs.FileDiffStat, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()
	el, ok := c.items[projectID]
	if !ok {
		return nil, false
	}
	entry := el.Value.(*diffCacheEntry)
	if entry.repoDir != repoDir || time.Now().After(entry.expires) {
		c.deleteLocked(projectID)
		return nil, false
	}
	c.order.MoveToFront(el)
	return cloneFileDiffStats(entry.stats), true
}

func (c *ReadCache) generation(projectID string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()
	return c.gen[projectID]
}

func (c *ReadCache) putIfCurrent(projectID, repoDir string, gen uint64, stats []vcs.FileDiffStat) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()
	if c.gen[projectID] != gen {
		return
	}
	c.deleteLocked(projectID)
	now := time.Now()
	c.purgeExpiredLocked(now)
	el := c.order.PushFront(&diffCacheEntry{
		id:      projectID,
		repoDir: repoDir,
		stats:   cloneFileDiffStats(stats),
		expires: now.Add(c.ttl),
	})
	c.items[projectID] = el
	for c.order.Len() > c.limit {
		back := c.order.Back()
		if back == nil {
			break
		}
		old := back.Value.(*diffCacheEntry)
		c.order.Remove(back)
		delete(c.items, old.id)
	}
}

func (c *ReadCache) deleteLocked(projectID string) {
	el, ok := c.items[projectID]
	if !ok {
		return
	}
	c.order.Remove(el)
	delete(c.items, projectID)
}

func (c *ReadCache) purgeExpiredLocked(now time.Time) {
	for id, el := range c.items {
		entry := el.Value.(*diffCacheEntry)
		if now.After(entry.expires) {
			c.order.Remove(el)
			delete(c.items, id)
		}
	}
}

func cloneFileDiffStats(in []vcs.FileDiffStat) []vcs.FileDiffStat {
	out := make([]vcs.FileDiffStat, len(in))
	copy(out, in)
	return out
}
