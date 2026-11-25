package discovery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/fsnotify/fsnotify"
)

const maxWatchSubdirDepth = 3

func (c *DiscoveryCache) watchLoop(ctx context.Context) {
	defer c.wg.Done()

	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer == nil {
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer = nil
		timerC = nil
	}
	defer stopTimer()

	resetDebounce := func() {
		if timer == nil {
			timer = time.NewTimer(c.debounce)
			timerC = timer.C
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(c.debounce)
	}

	for {
		select {
		case <-ctx.Done():
			return

		case event, ok := <-c.watcher.Events:
			if !ok {
				return
			}
			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			if event.Op&fsnotify.Create != 0 {
				if info, err := os.Lstat(event.Name); err == nil && info.IsDir() {
					c.addWatchTree(filepath.Dir(event.Name), event.Name, 0)
				}
			}
			resetDebounce()

		case _, ok := <-c.watcher.Errors:
			if !ok {
				return
			}

		case <-timerC:
			timer = nil
			timerC = nil
			c.refreshSkills(ctx)
		}
	}
}

func (c *DiscoveryCache) syncWatches(projectDirs []string) {
	roots := c.watchRoots(projectDirs)
	for _, root := range roots {
		c.addWatchTree(root, root, 0)
	}
}

func (c *DiscoveryCache) watchRoots(projectDirs []string) []string {
	var roots []string
	if globalDir := strings.TrimSpace(c.skillRegistry.GlobalDir()); globalDir != "" {
		roots = append(roots, globalDir)
	}
	for _, dir := range projectDirs {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			continue
		}
		roots = append(
			roots,
			filepath.Join(trimmed, ".agents"),
			filepath.Join(trimmed, ".agents", "skills"),
			filepath.Join(trimmed, ".claude"),
			filepath.Join(trimmed, ".claude", "commands"),
		)
	}
	for _, cfgDir := range c.configDirs {
		if trimmed := strings.TrimSpace(cfgDir); trimmed != "" {
			roots = append(roots, trimmed)
		}
	}
	return roots
}

func (c *DiscoveryCache) addWatchTree(root, dir string, depth int) {
	resolvedDir, err := config.ValidateWorkspacePath([]string{root}, dir)
	if err != nil {
		return
	}
	info, err := os.Stat(resolvedDir)
	if err != nil || !info.IsDir() {
		return
	}

	c.watchMu.Lock()
	if c.closed {
		c.watchMu.Unlock()
		return
	}
	if _, exists := c.watched[resolvedDir]; !exists {
		if err := c.watcher.Add(resolvedDir); err == nil || errors.Is(err, os.ErrExist) {
			c.watched[resolvedDir] = struct{}{}
		}
	}
	c.watchMu.Unlock()

	if depth >= maxWatchSubdirDepth {
		return
	}

	entries, err := os.ReadDir(resolvedDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c.addWatchTree(root, filepath.Join(resolvedDir, entry.Name()), depth+1)
	}
}
