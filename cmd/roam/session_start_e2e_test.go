package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/webui"
)

func TestPhoneSessionWorkspaceE2E(t *testing.T) {
	isolateUpEnv(t)

	cfgDir := t.TempDir()
	tempRoot := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(tempRoot); err == nil {
		tempRoot = resolved
	}
	demoRepoPath := filepath.Join(tempRoot, "demo-repo")
	if err := os.MkdirAll(demoRepoPath, 0o755); err != nil {
		t.Fatalf("create demo-repo dir: %v", err)
	}

	cfgYAML := fmt.Sprintf("workspace_roots:\n  - %q\n", tempRoot)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	const owner = "tester@example.com"

	deadline, stopDeadline := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	var stdout, stderr safeBuf
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveUp(runCtx, upOptions{
			lan:       true,
			bindLAN:   true,
			addr:      "0.0.0.0:0",
			owner:     owner,
			configDir: cfgDir,
		}, &stdout, &stderr)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-serveDone:
		case <-time.After(3 * time.Second):
		}
	})

	pairURL := waitForPairURL(t, deadline, &stdout, &stderr, serveDone)
	parsed, err := url.Parse(pairURL)
	if err != nil {
		t.Fatalf("parse printed pair URL %q: %v", pairURL, err)
	}
	origin := parsed.Scheme + "://" + parsed.Host
	token := strings.TrimPrefix(parsed.Path, "/pair/")
	if parsed.Scheme == "" || parsed.Host == "" || token == "" || token == parsed.Path {
		t.Fatalf("printed pair URL %q does not have scheme, host, and /pair/<token>", pairURL)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 3 * time.Second}

	waitForHealthz(t, deadline, client, origin, &stderr, serveDone)

	pairStatus, pairBody := postPair(t, deadline, client, origin, token, "Phone")
	if pairStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want %d (body: %s)", pairStatus, http.StatusOK, pairBody)
	}

	if webui.Dist == nil {
		t.Log("webui.Dist is nil (built without -tags embedweb); skipping embedded PWA asset checks")
	} else {
		rootURL := origin + "/"
		htmlReq, err := http.NewRequestWithContext(deadline, http.MethodGet, rootURL, nil)
		if err != nil {
			t.Fatalf("new GET %s request: %v", rootURL, err)
		}
		htmlResp, err := client.Do(htmlReq)
		if err != nil {
			t.Fatalf("GET %s: %v", rootURL, err)
		}
		htmlBody, readErr := io.ReadAll(htmlResp.Body)
		htmlResp.Body.Close()
		if readErr != nil {
			t.Fatalf("read GET %s body: %v", rootURL, readErr)
		}
		if htmlResp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d\nbody: %s", rootURL, htmlResp.StatusCode, http.StatusOK, string(htmlBody))
		}

		match := scriptSrcPattern.FindSubmatch(htmlBody)
		if match == nil {
			t.Fatalf("GET %s HTML missing <script src=\"...js\"> asset reference:\n%s", rootURL, string(htmlBody))
		}
		assetRef, err := url.Parse(string(match[1]))
		if err != nil {
			t.Fatalf("parse script src %q: %v", string(match[1]), err)
		}
		rootParsed, err := url.Parse(rootURL)
		if err != nil {
			t.Fatalf("parse root URL %q: %v", rootURL, err)
		}
		assetURL := rootParsed.ResolveReference(assetRef).String()

		assetReq, err := http.NewRequestWithContext(deadline, http.MethodGet, assetURL, nil)
		if err != nil {
			t.Fatalf("new GET %s request: %v", assetURL, err)
		}
		assetResp, err := client.Do(assetReq)
		if err != nil {
			t.Fatalf("GET %s: %v", assetURL, err)
		}
		assetBody, readErr := io.ReadAll(assetResp.Body)
		assetResp.Body.Close()
		if readErr != nil {
			t.Fatalf("read GET %s body: %v", assetURL, readErr)
		}
		if assetResp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", assetURL, assetResp.StatusCode, http.StatusOK)
		}

		const wantWorkspaceUI = "Start session"
		if !strings.Contains(string(assetBody), wantWorkspaceUI) {
			t.Fatalf("embedded JS bundle %s is stale: missing %q", assetURL, wantWorkspaceUI)
		}
	}

	capsReq, err := http.NewRequestWithContext(deadline, http.MethodGet, origin+"/api/v1/capabilities", nil)
	if err != nil {
		t.Fatalf("new GET /api/v1/capabilities request: %v", err)
	}
	capsResp, err := client.Do(capsReq)
	if err != nil {
		t.Fatalf("GET /api/v1/capabilities: %v", err)
	}
	capsBody, readErr := io.ReadAll(capsResp.Body)
	capsResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read GET /api/v1/capabilities body: %v", readErr)
	}
	if capsResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/capabilities status = %d, want %d (body: %s)", capsResp.StatusCode, http.StatusOK, string(capsBody))
	}

	var caps struct {
		WorkspaceRoots []string `json:"workspace_roots"`
	}
	if err := json.Unmarshal(capsBody, &caps); err != nil {
		t.Fatalf("decode GET /api/v1/capabilities JSON %q: %v", string(capsBody), err)
	}
	if !slices.Contains(caps.WorkspaceRoots, tempRoot) {
		t.Fatalf("GET /api/v1/capabilities workspace_roots = %v, want to contain %q", caps.WorkspaceRoots, tempRoot)
	}

	createPayload, err := json.Marshal(map[string]any{
		"name":     "demo-repo",
		"path":     demoRepoPath,
		"init_git": false,
	})
	if err != nil {
		t.Fatalf("marshal create project payload: %v", err)
	}
	createReq, err := http.NewRequestWithContext(deadline, http.MethodPost, origin+"/api/v1/projects", bytes.NewReader(createPayload))
	if err != nil {
		t.Fatalf("new POST /api/v1/projects request: %v", err)
	}
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Origin", origin)

	createResp, err := client.Do(createReq)
	if err != nil {
		t.Fatalf("POST /api/v1/projects: %v", err)
	}
	createBody, readErr := io.ReadAll(createResp.Body)
	createResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read POST /api/v1/projects body: %v", readErr)
	}
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/projects status = %d, want %d (body: %s)", createResp.StatusCode, http.StatusCreated, string(createBody))
	}

	listProjReq, err := http.NewRequestWithContext(deadline, http.MethodGet, origin+"/api/v1/projects", nil)
	if err != nil {
		t.Fatalf("new GET /api/v1/projects request: %v", err)
	}
	listProjResp, err := client.Do(listProjReq)
	if err != nil {
		t.Fatalf("GET /api/v1/projects: %v", err)
	}
	listProjBody, readErr := io.ReadAll(listProjResp.Body)
	listProjResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read GET /api/v1/projects body: %v", readErr)
	}
	if listProjResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/projects status = %d, want %d (body: %s)", listProjResp.StatusCode, http.StatusOK, string(listProjBody))
	}

	var projPage struct {
		Items []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listProjBody, &projPage); err != nil {
		t.Fatalf("decode GET /api/v1/projects JSON %q: %v", string(listProjBody), err)
	}
	foundDemoRepo := false
	for _, p := range projPage.Items {
		if p.Name == "demo-repo" {
			foundDemoRepo = true
			break
		}
	}
	if !foundDemoRepo {
		t.Fatalf("GET /api/v1/projects items = %+v, want project named \"demo-repo\"", projPage.Items)
	}

	listSessReq, err := http.NewRequestWithContext(deadline, http.MethodGet, origin+"/api/v1/sessions", nil)
	if err != nil {
		t.Fatalf("new GET /api/v1/sessions request: %v", err)
	}
	listSessResp, err := client.Do(listSessReq)
	if err != nil {
		t.Fatalf("GET /api/v1/sessions: %v", err)
	}
	listSessBody, readErr := io.ReadAll(listSessResp.Body)
	listSessResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read GET /api/v1/sessions body: %v", readErr)
	}
	if listSessResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/sessions status = %d, want %d (body: %s)", listSessResp.StatusCode, http.StatusOK, string(listSessBody))
	}

	var sessPage struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(listSessBody, &sessPage); err != nil {
		t.Fatalf("decode GET /api/v1/sessions JSON %q: %v", string(listSessBody), err)
	}
	if sessPage.Items == nil {
		t.Fatalf("GET /api/v1/sessions missing items array (body: %s)", string(listSessBody))
	}
}
