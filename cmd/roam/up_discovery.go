package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
)

const (
	startupDiscoveryTimeout      = 1500 * time.Millisecond
	startupDiscoveryProbeTimeout = 500 * time.Millisecond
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
