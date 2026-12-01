package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
)

const (
	startupDiscoveryTimeout      = 1500 * time.Millisecond
	startupDiscoveryProbeTimeout = 500 * time.Millisecond
	connectProviderProbeTimeout  = 3 * time.Second
)

type startupCatalogScanner interface {
	Scan(ctx context.Context, workspaceRoots []string) (discovery.Result, error)
}

func defaultStartupScanner() startupCatalogScanner {
	return discovery.NewScanner(discovery.Options{
		ProbeTimeout: startupDiscoveryProbeTimeout,
		ForgeAuthChecker: func(context.Context, string) (bool, error) {
			return false, nil
		},
	})
}

func syncStartupCatalog(
	ctx context.Context,
	cfgDir string,
	existing config.Bundle,
	scanner startupCatalogScanner,
	stderr io.Writer,
) config.Bundle {
	if scanner == nil {
		scanner = defaultStartupScanner()
	}

	scanCtx, cancel := context.WithTimeout(ctx, startupDiscoveryTimeout)
	defer cancel()

	discovered, err := scanner.Scan(scanCtx, nil)
	if err != nil {
		if ctx.Err() == nil && stderr != nil {
			fmt.Fprintf(stderr, "roam up: warning: startup discovery failed: %v\n", err)
		}
		return existing
	}

	merged := discovery.MergeBundle(existing, discovered)
	persistCatalogFile(cfgDir, "agents.yaml", existing.Agents, merged.Agents, agentsDocument{Agents: merged.Agents}, stderr)
	persistCatalogFile(cfgDir, "providers.yaml", existing.Providers, merged.Providers, providersDocument{Providers: merged.Providers}, stderr)
	return merged
}

func persistCatalogFile[T any](
	cfgDir string,
	filename string,
	existing []T,
	merged []T,
	document any,
	stderr io.Writer,
) {
	if len(merged) == 0 {
		return
	}
	if !catalogNeedsWrite(cfgDir, filename, existing, merged) {
		return
	}
	if err := writeValidatedYAML(cfgDir, filename, document); err != nil && stderr != nil {
		fmt.Fprintf(stderr, "roam up: warning: failed to persist %s: %v\n", filename, err)
	}
}

func catalogNeedsWrite[T any](cfgDir, filename string, existing, merged []T) bool {
	if !reflect.DeepEqual(existing, merged) {
		return true
	}
	_, err := os.Stat(filepath.Join(cfgDir, filename))
	return errors.Is(err, os.ErrNotExist)
}

func writeStartupCatalogSummary(w io.Writer, bundle config.Bundle) {
	if w == nil {
		return
	}
	agentCount := len(bundle.Agents)
	providerCount := len(bundle.Providers)
	if agentCount == 0 && providerCount == 0 {
		fmt.Fprintln(w, "No agents or providers detected. Install a supported CLI agent, start Ollama/LM Studio, or run `roam agent add` / `roam provider add`.")
		return
	}

	modelCount := 0
	for _, a := range bundle.Agents {
		modelCount += len(a.Models)
	}
	for _, p := range bundle.Providers {
		modelCount += len(p.Models)
	}

	fmt.Fprintf(
		w,
		"Catalog: %s, %s, %s\n",
		pluralCount(agentCount, "agent", "agents"),
		pluralCount(providerCount, "provider", "providers"),
		pluralCount(modelCount, "model", "models"),
	)
}

func pluralCount(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

type catalogController struct {
	mu      sync.Mutex
	cfgDir  string
	catalog *server.LiveCatalog
	engine  *session.SessionEngine
	scanner startupCatalogScanner
}

func newCatalogController(
	cfgDir string,
	catalog *server.LiveCatalog,
	engine *session.SessionEngine,
) *catalogController {
	return &catalogController{
		cfgDir:  cfgDir,
		catalog: catalog,
		engine:  engine,
	}
}

func (c *catalogController) Rescan(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	existing, err := config.LoadDir(c.cfgDir)
	if err != nil {
		return err
	}

	scanner := c.scanner
	if scanner == nil {
		scanner = defaultStartupScanner()
	}

	scanCtx, cancel := context.WithTimeout(ctx, startupDiscoveryTimeout)
	defer cancel()

	discovered, err := scanner.Scan(scanCtx, nil)
	if err != nil {
		return fmt.Errorf("rescan capabilities: %w", err)
	}

	merged := discovery.MergeBundle(existing, discovered)
	if len(merged.Agents) > 0 && catalogNeedsWrite(c.cfgDir, "agents.yaml", existing.Agents, merged.Agents) {
		if err := writeValidatedYAML(c.cfgDir, "agents.yaml", agentsDocument{Agents: merged.Agents}); err != nil {
			return fmt.Errorf("persist agents.yaml: %w", err)
		}
	}
	if len(merged.Providers) > 0 && catalogNeedsWrite(c.cfgDir, "providers.yaml", existing.Providers, merged.Providers) {
		if err := writeValidatedYAML(c.cfgDir, "providers.yaml", providersDocument{Providers: merged.Providers}); err != nil {
			return fmt.Errorf("persist providers.yaml: %w", err)
		}
	}

	c.applyBundle(merged, discovered.Forges)
	return nil
}

func (c *catalogController) ConnectProvider(ctx context.Context, req server.ConnectProviderRequest) (config.ProviderSpec, error) {
	spec := config.ProviderSpec{
		ID:            strings.TrimSpace(req.ID),
		BaseURL:       strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
		APIKeyEnv:     strings.TrimSpace(req.APIKeyEnv),
		SupportsAudio: req.SupportsAudio,
	}
	if err := validateProbeURL(spec.BaseURL + "/models"); err != nil {
		return config.ProviderSpec{}, err
	}

	probeCtx, cancel := context.WithTimeout(ctx, connectProviderProbeTimeout)
	defer cancel()

	models, err := probeProviderModels(probeCtx, spec.BaseURL, spec.APIKeyEnv)
	if err != nil {
		return config.ProviderSpec{}, fmt.Errorf("%w: %v", server.ErrProviderUnreachable, err)
	}
	spec.Models = models

	c.mu.Lock()
	defer c.mu.Unlock()

	bundle, err := config.LoadDir(c.cfgDir)
	if err != nil {
		return config.ProviderSpec{}, err
	}
	bundle.Providers = upsertProvider(bundle.Providers, spec)
	if err := writeValidatedYAML(c.cfgDir, "providers.yaml", providersDocument{Providers: bundle.Providers}); err != nil {
		return config.ProviderSpec{}, fmt.Errorf("persist providers.yaml: %w", err)
	}

	c.applyBundle(bundle, nil)
	return spec, nil
}

func (c *catalogController) applyBundle(bundle config.Bundle, forges []discovery.ForgeStatus) {
	if c.catalog != nil {
		prev := c.catalog.Snapshot()
		nextForges := prev.Forges
		if forges != nil {
			nextForges = forges
		}
		c.catalog.Update(server.CatalogSnapshot{
			Agents:    bundle.Agents,
			Providers: bundle.Providers,
			Skills:    prev.Skills,
			Forges:    nextForges,
		})
	}
	if c.engine != nil {
		c.engine.SetProviders(sessionProviders(bundle))
	}
}
