package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/webui"
)

var scriptSrcPattern = regexp.MustCompile(`<script[^>]+src="([^"]+\.js)"`)

func TestPairE2EEmbeddedPWAAndCookieJar(t *testing.T) {
	isolateUpEnv(t)
	cfgDir := t.TempDir()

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

	if webui.Dist == nil {
		t.Log("webui.Dist is nil (built without -tags embedweb); skipping embedded PWA asset checks")
	} else {
		htmlReq, err := http.NewRequestWithContext(deadline, http.MethodGet, pairURL, nil)
		if err != nil {
			t.Fatalf("new GET %s request: %v", pairURL, err)
		}
		htmlResp, err := client.Do(htmlReq)
		if err != nil {
			t.Fatalf("GET %s: %v", pairURL, err)
		}
		htmlBody, readErr := io.ReadAll(htmlResp.Body)
		htmlResp.Body.Close()
		if readErr != nil {
			t.Fatalf("read GET %s body: %v", pairURL, readErr)
		}
		if htmlResp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d\nbody: %s", pairURL, htmlResp.StatusCode, http.StatusOK, string(htmlBody))
		}

		match := scriptSrcPattern.FindSubmatch(htmlBody)
		if match == nil {
			t.Fatalf("GET %s HTML missing <script src=\"...js\"> asset reference:\n%s", pairURL, string(htmlBody))
		}
		assetRef, err := url.Parse(string(match[1]))
		if err != nil {
			t.Fatalf("parse script src %q: %v", string(match[1]), err)
		}
		assetURL := parsed.ResolveReference(assetRef).String()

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

		const wantPairUI = "Paste token or /pair/<token> URL"
		if !strings.Contains(string(assetBody), wantPairUI) {
			t.Fatalf("embedded JS bundle %s is stale: missing %q", assetURL, wantPairUI)
		}
	}

	pairStatus, pairBody := postPair(t, deadline, client, origin, token, "Phone")
	if pairStatus != http.StatusOK {
		t.Fatalf("POST /api/v1/pair status = %d, want %d (body: %s)", pairStatus, http.StatusOK, pairBody)
	}

	meReq, err := http.NewRequestWithContext(deadline, http.MethodGet, origin+"/api/v1/me", nil)
	if err != nil {
		t.Fatalf("new GET /api/v1/me request: %v", err)
	}
	meResp, err := client.Do(meReq)
	if err != nil {
		t.Fatalf("GET /api/v1/me: %v", err)
	}
	meBody, readErr := io.ReadAll(meResp.Body)
	meResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read GET /api/v1/me body: %v", readErr)
	}
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/me status = %d, want %d (body: %s)", meResp.StatusCode, http.StatusOK, string(meBody))
	}

	var me struct {
		DeviceID      string `json:"device_id"`
		TailscaleUser string `json:"tailscale_user"`
		PairedAt      int64  `json:"paired_at"`
	}
	if err := json.Unmarshal(meBody, &me); err != nil {
		t.Fatalf("decode GET /api/v1/me JSON %q: %v", string(meBody), err)
	}
	if me.DeviceID == "" {
		t.Fatalf("GET /api/v1/me device_id is empty (body: %s)", string(meBody))
	}
	if me.TailscaleUser != owner {
		t.Fatalf("GET /api/v1/me tailscale_user = %q, want %q", me.TailscaleUser, owner)
	}
	if me.PairedAt <= 0 {
		t.Fatalf("GET /api/v1/me paired_at = %d, want > 0", me.PairedAt)
	}

	replayStatus, replayBody := postPair(t, deadline, client, origin, token, "Phone")
	if replayStatus != http.StatusUnauthorized {
		t.Fatalf("replay POST /api/v1/pair status = %d, want %d (body: %s)", replayStatus, http.StatusUnauthorized, replayBody)
	}
}

func waitForPairURL(t *testing.T, ctx context.Context, stdout, stderr *safeBuf, serveDone <-chan error) string {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if pairURL := absolutePairURL(stdout.String()); pairURL != "" {
			return pairURL
		}
		select {
		case err := <-serveDone:
			t.Fatalf("serveUp exited before printing /pair/<token> URL: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		case <-ctx.Done():
			t.Fatalf("timed out waiting for /pair/<token> URL: %v\nstdout:\n%s\nstderr:\n%s", ctx.Err(), stdout.String(), stderr.String())
		case <-ticker.C:
		}
	}
}

func waitForHealthz(t *testing.T, ctx context.Context, client *http.Client, origin string, stderr *safeBuf, serveDone <-chan error) {
	t.Helper()
	endpoint := origin + "/healthz"
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		select {
		case err := <-serveDone:
			t.Fatalf("serveUp exited before /healthz responded: %v\nstderr:\n%s", err, stderr.String())
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			t.Fatalf("new GET %s request: %v", endpoint, err)
		}
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
			lastErr = nil
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s (last err: %v)\nstderr:\n%s", endpoint, lastErr, stderr.String())
		case <-ticker.C:
		}
	}
}

func postPair(t *testing.T, ctx context.Context, client *http.Client, origin, token, deviceName string) (int, string) {
	t.Helper()
	payload, err := json.Marshal(map[string]string{
		"code":        token,
		"device_name": deviceName,
	})
	if err != nil {
		t.Fatalf("marshal pair payload: %v", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/v1/pair", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("new POST /api/v1/pair request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/v1/pair: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST /api/v1/pair response: %v", err)
	}
	return resp.StatusCode, string(body)
}
