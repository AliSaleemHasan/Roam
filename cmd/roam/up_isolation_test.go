package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func writeSlowBlockingAgent(t *testing.T, dir, name, markerPath string, sleepSeconds int) string {
	t.Helper()
	sleepBin, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatalf("locate sleep binary before isolating PATH: %v", err)
	}
	script := fmt.Sprintf("#!/bin/sh\nprintf 'probed\\n' > '%s'\nexec '%s' %d\n",
		strings.ReplaceAll(markerPath, "'", "'\\''"),
		strings.ReplaceAll(sleepBin, "'", "'\\''"),
		sleepSeconds,
	)
	binPath := filepath.Join(dir, name)
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake agent %q: %v", binPath, err)
	}
	return binPath
}

func writeMarkerACPBinary(t *testing.T, dir, name, markerPath string, models []string) string {
	t.Helper()
	type modelEntry struct {
		ModelID string `json:"modelId"`
		Name    string `json:"name"`
	}
	entries := make([]modelEntry, 0, len(models))
	for _, m := range models {
		entries = append(entries, modelEntry{ModelID: m, Name: m})
	}
	sessionResp, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"result": map[string]any{
			"sessionId": "probe-session-1",
			"models": map[string]any{
				"currentModelId":  models[0],
				"availableModels": entries,
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal fake ACP session/new response: %v", err)
	}

	script := fmt.Sprintf(`#!/bin/sh
printf 'probed\n' > '%s'
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      printf '%%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}'
      ;;
    *'"method":"session/new"'*)
      printf '%%s\n' '%s'
      exit 0
      ;;
  esac
done
`,
		strings.ReplaceAll(markerPath, "'", "'\\''"),
		strings.ReplaceAll(string(sessionResp), "'", "'\\''"),
	)

	binPath := filepath.Join(dir, name)
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake marker ACP binary %q: %v", binPath, err)
	}
	return binPath
}

func startHostileLocalProviders(t *testing.T) (ollamaHits, lmStudioHits *atomic.Int32) {
	t.Helper()
	ollamaHits = &atomic.Int32{}
	lmStudioHits = &atomic.Int32{}

	fakeOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ollamaHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"host-ollama-leak"}]}`))
	}))
	t.Cleanup(fakeOllama.Close)

	fakeLMStudio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lmStudioHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"host-lmstudio-leak"}]}`))
	}))
	t.Cleanup(fakeLMStudio.Close)

	stubLocalDiscoveryHTTP(t, fakeOllama.URL, fakeLMStudio.URL)
	return ollamaHits, lmStudioHits
}

func TestIsolateUpEnvIsolatesHomePathAndLocalProviders(t *testing.T) {
	origHome := os.Getenv("HOME")
	ollamaHits, lmStudioHits := startHostileLocalProviders(t)

	fakeBinDir := t.TempDir()
	agyMarker := filepath.Join(t.TempDir(), "agy-probed")
	writeSlowBlockingAgent(t, fakeBinDir, "agy", agyMarker, 5)
	t.Setenv("PATH", fakeBinDir)

	isolateUpEnv(t)

	gotHome := os.Getenv("HOME")
	if gotHome == "" || gotHome == origHome {
		t.Fatalf("isolateUpEnv did not isolate HOME: got %q, orig %q", gotHome, origHome)
	}

	cfgDir := t.TempDir()
	deadline, stopDeadline := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	rc := startRun(runCtx, "up", "--lan", "--no-pair", "--config-dir", cfgDir, "--owner", testOwnerLogin)
	t.Cleanup(func() {
		stop()
		select {
		case <-rc.done:
		case <-time.After(2 * time.Second):
		}
	})

	out, err := rc.waitUntil(deadline, func(s string) bool {
		return listenBase(s) != ""
	})
	base := listenBase(out)
	if base == "" || err != nil {
		t.Fatalf("roam up --lan --no-pair did not become ready within 2s under isolateUpEnv: %v\n%s", err, out)
	}
	if err := waitHealth(deadline, rc, base); err != nil {
		t.Fatalf("roam up --lan --no-pair /healthz failed within 2s: %v\n%s", err, rc.output())
	}

	stop()
	code, waitErr := rc.waitExit(deadline)
	if waitErr != nil {
		t.Fatalf("roam up --lan --no-pair did not exit within 2s after cancel: %v", waitErr)
	}
	if code != 0 {
		t.Fatalf("roam up --lan --no-pair exit code = %d, want 0\n%s", code, rc.output())
	}

	if fileExists(agyMarker) {
		t.Fatal("isolateUpEnv allowed roam up to invoke outer PATH agent `agy`")
	}
	if hits := ollamaHits.Load(); hits != 0 {
		t.Fatalf("isolateUpEnv allowed %d probe(s) to localhost Ollama (11434)", hits)
	}
	if hits := lmStudioHits.Load(); hits != 0 {
		t.Fatalf("isolateUpEnv allowed %d probe(s) to localhost LM Studio (1234)", hits)
	}
	if fileExists(filepath.Join(cfgDir, "agents.yaml")) {
		t.Fatal("agents.yaml was created despite isolateUpEnv")
	}
	if fileExists(filepath.Join(cfgDir, "providers.yaml")) {
		t.Fatal("providers.yaml was created despite isolateUpEnv")
	}
}

func TestNonDiscoveryUpTestsIgnoreHostAgentsAndLocalProviders(t *testing.T) {
	cases := []struct {
		name string
		fn   func(*testing.T)
	}{
		{name: "up_test/TestUpLANPrintsPairURLAndReturnsOnCancel", fn: TestUpLANPrintsPairURLAndReturnsOnCancel},
		{name: "up_test/TestNoPairOmitsQRAndRejectsPair", fn: TestNoPairOmitsQRAndRejectsPair},
		{name: "up_lan_test/TestUpLANBindLANPrintsLaptopAndPhoneURLs", fn: TestUpLANBindLANPrintsLaptopAndPhoneURLs},
		{name: "up_lan_cookie_test/TestUpLANPairsOverHTTPWithCookieJar", fn: TestUpLANPairsOverHTTPWithCookieJar},
		{name: "startup_ux_test/TestUpLANBindLANServesPhoneAndRejectsForeignOrigin", fn: TestUpLANBindLANServesPhoneAndRejectsForeignOrigin},
		{name: "pair_e2e_test/TestPairE2EEmbeddedPWAAndCookieJar", fn: TestPairE2EEmbeddedPWAAndCookieJar},
		{name: "session_start_e2e_test/TestPhoneSessionWorkspaceE2E", fn: TestPhoneSessionWorkspaceE2E},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ollamaHits, lmStudioHits := startHostileLocalProviders(t)

			fakeBinDir := t.TempDir()
			agyMarker := filepath.Join(t.TempDir(), "agy-probed")
			writeSlowBlockingAgent(t, fakeBinDir, "agy", agyMarker, 3)
			t.Setenv("PATH", fakeBinDir)

			t.Run("run", tc.fn)

			if fileExists(agyMarker) {
				t.Fatalf("%s invoked outer PATH agent `agy`; expected isolateUpEnv(t)", tc.name)
			}
			if hits := ollamaHits.Load(); hits != 0 {
				t.Fatalf("%s made %d probe(s) to localhost Ollama (11434); expected isolateUpEnv(t)", tc.name, hits)
			}
			if hits := lmStudioHits.Load(); hits != 0 {
				t.Fatalf("%s made %d probe(s) to localhost LM Studio (1234); expected isolateUpEnv(t)", tc.name, hits)
			}
		})
	}
}

func TestUpIsolationPreservesRealUpDiscovery(t *testing.T) {
	isolateHome(t)
	stubLocalDiscoveryHTTP(t, "", "")

	fakeBinDir := t.TempDir()
	agyMarker := filepath.Join(t.TempDir(), "real-agy-probed")
	writeMarkerACPBinary(t, fakeBinDir, "agy", agyMarker, []string{"real-discovery-model"})
	t.Setenv("PATH", fakeBinDir)

	t.Run("run", TestRealUpDiscoversInstalledACPAgentModels)

	if !fileExists(agyMarker) {
		t.Fatal("TestRealUpDiscoversInstalledACPAgentModels did not probe host PATH agent `agy`; real_up_discovery_test.go must remain unisolated")
	}
}
