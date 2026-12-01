package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/server"
	"gopkg.in/yaml.v3"
)

func startAndPairRealUp(t *testing.T, cfgDir string) (origin string, client *http.Client, stdout, stderr *safeBuf, stop func()) {
	t.Helper()

	deadline, stopDeadline := context.WithTimeout(context.Background(), 30*time.Second)
	runCtx, cancelRun := context.WithCancel(deadline)

	stdout = &safeBuf{}
	stderr = &safeBuf{}
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveUp(runCtx, upOptions{
			lan:       true,
			addr:      "127.0.0.1:0",
			owner:     testOwnerLogin,
			configDir: cfgDir,
		}, stdout, stderr)
	}()

	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			cancelRun()
			select {
			case <-serveDone:
			case <-time.After(5 * time.Second):
			}
			stopDeadline()
		})
	}
	t.Cleanup(stop)

	pairURL := waitForPairURL(t, deadline, stdout, stderr, serveDone)
	parsed, err := url.Parse(pairURL)
	if err != nil {
		t.Fatalf("parse printed pair URL %q: %v", pairURL, err)
	}
	origin = parsed.Scheme + "://" + parsed.Host
	token := strings.TrimPrefix(parsed.Path, "/pair/")
	if parsed.Scheme == "" || parsed.Host == "" || token == "" || token == parsed.Path {
		t.Fatalf("printed pair URL %q missing scheme/host/token", pairURL)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client = &http.Client{
		Jar:       jar,
		Timeout:   15 * time.Second,
		Transport: &http.Transport{},
	}

	waitForHealthz(t, deadline, client, origin, stderr, serveDone)

	pairStatus, pairBody := postPair(t, deadline, client, origin, token, "RealDiscoveryTestPhone")
	if pairStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want 200 (body: %s)", pairStatus, pairBody)
	}
	return origin, client, stdout, stderr, stop
}

func postRealAuthedJSON(t *testing.T, client *http.Client, origin, path, idemKey string, payload any) (int, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s payload: %v", path, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new POST %s request: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.Header.Set(server.IdempotencyKeyHeader, idemKey)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	body, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read POST %s response: %v", path, readErr)
	}
	return resp.StatusCode, body
}

func findAgentSpec(agents []config.AgentSpec, id string) (config.AgentSpec, bool) {
	for _, a := range agents {
		if a.ID == id {
			return a, true
		}
	}
	return config.AgentSpec{}, false
}

func findCapabilityAgent(caps capabilitiesResponse, id string) (models []string, found bool) {
	for _, a := range caps.Agents {
		if a.ID == id {
			return a.Models, true
		}
	}
	return nil, false
}

func TestRealUpDiscoversInstalledACPAgentModels(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skipf("agy not installed on PATH: %v", err)
	}

	cfgDir := t.TempDir()
	origin, client, _, stderr, stop := startAndPairRealUp(t, cfgDir)
	defer stop()

	agentsPath := filepath.Join(cfgDir, "agents.yaml")
	info, err := os.Stat(agentsPath)
	if err != nil {
		t.Fatalf("expected agents.yaml at %s: %v\nstderr:\n%s", agentsPath, err, stderr.String())
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("agents.yaml mode = %#o, want 0o600", perm)
	}

	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s): %v", cfgDir, err)
	}
	diskAgy, ok := findAgentSpec(bundle.Agents, "agy")
	if !ok {
		t.Fatalf("agents.yaml missing agy agent: %+v", bundle.Agents)
	}
	if diskAgy.Protocol != config.ProtocolACP {
		t.Fatalf("agents.yaml agy protocol = %q, want %q", diskAgy.Protocol, config.ProtocolACP)
	}
	if diskAgy.Command != agyPath {
		t.Fatalf("agents.yaml agy command = %q, want %q", diskAgy.Command, agyPath)
	}
	if !reflect.DeepEqual(diskAgy.Args, []string{"acp"}) {
		t.Fatalf("agents.yaml agy args = %v, want [acp]", diskAgy.Args)
	}
	if len(diskAgy.Models) == 0 {
		t.Fatalf("agents.yaml agy models is empty; expected real discovered models (stderr:\n%s)", stderr.String())
	}

	caps := fetchCapabilities(t, client, origin)
	capModels, ok := findCapabilityAgent(caps, "agy")
	if !ok {
		t.Fatalf("GET /api/v1/capabilities missing agy: %+v", caps.Agents)
	}
	if len(capModels) == 0 || !reflect.DeepEqual(capModels, diskAgy.Models) {
		t.Fatalf("GET /api/v1/capabilities agy models = %v, want %v", capModels, diskAgy.Models)
	}

	rescanStatus, rescanBody := postRealAuthedJSON(t, client, origin, "/api/v1/capabilities/rescan", "real-up-rescan-1", map[string]any{})
	if rescanStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/capabilities/rescan status = %d, want 200 (body: %s)", rescanStatus, string(rescanBody))
	}
	var rescanned capabilitiesResponse
	if err := json.Unmarshal(rescanBody, &rescanned); err != nil {
		t.Fatalf("decode POST /api/v1/capabilities/rescan: %v (body: %s)", err, string(rescanBody))
	}
	rescanModels, ok := findCapabilityAgent(rescanned, "agy")
	if !ok {
		t.Fatalf("POST /api/v1/capabilities/rescan missing agy: %+v", rescanned.Agents)
	}
	if len(rescanModels) == 0 {
		t.Fatalf("POST /api/v1/capabilities/rescan returned empty agy models")
	}

	bundleAfterRescan, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s) after rescan: %v", cfgDir, err)
	}
	diskAfterRescan, ok := findAgentSpec(bundleAfterRescan.Agents, "agy")
	if !ok {
		t.Fatalf("agents.yaml missing agy after rescan: %+v", bundleAfterRescan.Agents)
	}
	if !reflect.DeepEqual(diskAfterRescan.Args, []string{"acp"}) {
		t.Fatalf("agents.yaml agy args after rescan = %v, want [acp]", diskAfterRescan.Args)
	}
	if !reflect.DeepEqual(diskAfterRescan.Models, rescanModels) {
		t.Fatalf("agents.yaml agy models after rescan = %v, want %v", diskAfterRescan.Models, rescanModels)
	}
}

func TestRealUpHealsStaleAgentsYAMLWithEmptyArgsAndModels(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skipf("agy not installed on PATH: %v", err)
	}

	cfgDir := t.TempDir()
	staleDoc := agentsDocument{
		Agents: []config.AgentSpec{
			{
				ID:       "agy",
				Protocol: config.ProtocolACP,
				Command:  agyPath,
				Args:     []string{},
				Models:   []string{},
			},
		},
	}
	rawStale, err := yaml.Marshal(staleDoc)
	if err != nil {
		t.Fatalf("marshal stale agents.yaml: %v", err)
	}
	agentsPath := filepath.Join(cfgDir, "agents.yaml")
	if err := os.WriteFile(agentsPath, rawStale, 0o600); err != nil {
		t.Fatalf("write stale agents.yaml: %v", err)
	}

	origin, client, _, stderr, stop := startAndPairRealUp(t, cfgDir)
	defer stop()

	info, err := os.Stat(agentsPath)
	if err != nil {
		t.Fatalf("stat healed agents.yaml: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("healed agents.yaml mode = %#o, want 0o600", perm)
	}

	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		t.Fatalf("config.LoadDir(%s): %v", cfgDir, err)
	}
	healedAgy, ok := findAgentSpec(bundle.Agents, "agy")
	if !ok {
		t.Fatalf("healed agents.yaml missing agy: %+v", bundle.Agents)
	}
	if !reflect.DeepEqual(healedAgy.Args, []string{"acp"}) {
		t.Fatalf("healed agents.yaml agy args = %v, want [acp]", healedAgy.Args)
	}
	if len(healedAgy.Models) == 0 {
		t.Fatalf("healed agents.yaml agy models is empty; expected real discovered models (stderr:\n%s)", stderr.String())
	}

	caps := fetchCapabilities(t, client, origin)
	capModels, ok := findCapabilityAgent(caps, "agy")
	if !ok {
		t.Fatalf("GET /api/v1/capabilities missing agy: %+v", caps.Agents)
	}
	if !reflect.DeepEqual(capModels, healedAgy.Models) {
		t.Fatalf("GET /api/v1/capabilities agy models = %v, want %v", capModels, healedAgy.Models)
	}
}

type deadlineCapturingScanner struct {
	remaining time.Duration
	hasDL     bool
}

func (s *deadlineCapturingScanner) Scan(ctx context.Context, _ []string) (discovery.Result, error) {
	dl, ok := ctx.Deadline()
	s.hasDL = ok
	if ok {
		s.remaining = time.Until(dl)
	}
	return discovery.Result{}, nil
}

func TestRealUpStartupAndRescanScanBudgetSupportsACPProbes(t *testing.T) {
	if startupDiscoveryTimeout < 6*time.Second {
		t.Fatalf("startupDiscoveryTimeout = %v, want >= 6s so real ACP probes are not cancelled mid-handshake", startupDiscoveryTimeout)
	}
	if startupDiscoveryProbeTimeout != 500*time.Millisecond {
		t.Fatalf("startupDiscoveryProbeTimeout = %v, want 500ms for localhost HTTP probes", startupDiscoveryProbeTimeout)
	}

	cfgDir := t.TempDir()

	startupScanner := &deadlineCapturingScanner{}
	_ = syncStartupCatalog(context.Background(), cfgDir, config.Bundle{}, startupScanner, io.Discard)
	if !startupScanner.hasDL || startupScanner.remaining < 5500*time.Millisecond {
		t.Fatalf("syncStartupCatalog scan context budget = %v (hasDeadline=%v), want >= 5.5s", startupScanner.remaining, startupScanner.hasDL)
	}

	rescanScanner := &deadlineCapturingScanner{}
	ctrl := &catalogController{
		cfgDir:  cfgDir,
		scanner: rescanScanner,
	}
	if err := ctrl.Rescan(context.Background()); err != nil {
		t.Fatalf("catalogController.Rescan: %v", err)
	}
	if !rescanScanner.hasDL || rescanScanner.remaining < 5500*time.Millisecond {
		t.Fatalf("catalogController.Rescan scan context budget = %v (hasDeadline=%v), want >= 5.5s", rescanScanner.remaining, rescanScanner.hasDL)
	}
}
