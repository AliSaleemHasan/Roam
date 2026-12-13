package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/transport"
)

func TestMakefileDevAndDevPhoneTargets(t *testing.T) {
	text, err := os.ReadFile(filepath.Join(startupRepoRoot(t), "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	phony, rules := parseMakefile(string(text))
	build, ok := rules["build"]
	if !ok || len(build.recipe) == 0 {
		names := make([]string, 0, len(rules))
		for name := range rules {
			names = append(names, name)
		}
		t.Fatalf("Makefile parser did not read the existing build recipe (rules: %s)", strings.Join(names, ", "))
	}

	var problems []string
	if !makeWord(phony, "dev") {
		problems = append(problems, ".PHONY is missing dev")
	}
	if !makeWord(phony, "dev-phone") {
		problems = append(problems, ".PHONY is missing dev-phone")
	}
	dev, devOK := rules["dev"]
	if !devOK {
		problems = append(problems, "dev target is not defined")
	} else if !recipeInvokesRoamUp(dev.recipe, []string{"--lan"}, []string{"--bind-lan"}) {
		problems = append(problems, fmt.Sprintf("dev recipe = %q, want roam up --lan without --bind-lan", dev.recipe))
	}
	phone, phoneOK := rules["dev-phone"]
	if !phoneOK {
		problems = append(problems, "dev-phone target is not defined")
	} else if !recipeInvokesRoamUp(phone.recipe, []string{"--lan", "--bind-lan"}, nil) {
		problems = append(problems, fmt.Sprintf("dev-phone recipe = %q, want roam up --lan --bind-lan", phone.recipe))
	}
	if len(problems) > 0 {
		t.Fatalf("Makefile dev targets:\n%s\n.PHONY: %s", strings.Join(problems, "\n"), strings.Join(phony, " "))
	}
}

func TestUpLANBindLANServesPhoneAndRejectsForeignOrigin(t *testing.T) {
	isolateUpEnv(t)
	cfgDir := t.TempDir()

	ip, err := transport.DetectPrivateIPv4()
	if err != nil {
		t.Fatalf("DetectPrivateIPv4: %v", err)
	}
	ip = ip.To4()
	if !privateLANIPv4(ip) {
		t.Fatalf("DetectPrivateIPv4 = %v, want a non-loopback private IPv4", ip)
	}

	deadline, stopDeadline := context.WithTimeout(context.Background(), 8*time.Second)
	defer stopDeadline()
	runCtx, stop := context.WithCancel(deadline)
	defer stop()

	rc := startRun(runCtx, "up", "--lan", "--bind-lan", "--config-dir", cfgDir, "--owner", testOwnerLogin)
	t.Cleanup(func() {
		stop()
		select {
		case <-rc.done:
		case <-time.After(2 * time.Second):
		}
	})

	out, err := rc.waitUntil(deadline, lanPairOutputReady)
	phone := phoneURLPattern.FindStringSubmatch(out)
	if phone == nil || !laptopPortPattern.MatchString(out) {
		failMissingPhoneQR(t, rc.output(), err)
	}
	if strings.Contains(out, phone[1]+"/pair?code=") {
		t.Fatalf("startup text has %s/pair?code=, want %s/pair/<token>\n%s", phone[1], phone[1], out)
	}

	laptopPort := laptopPortPattern.FindStringSubmatch(out)
	if laptopPort == nil || phone == nil {
		t.Fatalf("startup text missing Laptop: http://127.0.0.1:<port> and Phone: http://<lan-ip>:<port>\n%s", out)
	}
	phoneURL, gotIP, gotPort := phone[1], phone[2], phone[3]
	if gotIP != ip.String() || gotPort != laptopPort[1] {
		t.Fatalf("Phone URL = %s, want http://%s:%s\n%s", phoneURL, ip, laptopPort[1], out)
	}
	laptopURL := "http://127.0.0.1:" + laptopPort[1]
	if phoneURL == laptopURL || gotIP == "127.0.0.1" {
		t.Fatalf("Phone URL = %s, want the LAN address, not the laptop URL", phoneURL)
	}
	code := pairingCode(out, phoneURL)
	if code == "" {
		if err != nil {
			failMissingPhoneQR(t, rc.output(), err)
		}
		t.Fatalf("startup text missing %s/pair/<token>\n%s", phoneURL, out)
	}
	if err != nil {
		t.Fatalf("roam up --lan --bind-lan printed %s/pair/%s but exited before the phone URL stayed reachable: %v\n%s", phoneURL, code, err, out)
	}
	pairURL := phoneURL + "/pair/" + code
	phoneArt, artErr := renderedQR(pairURL)
	if artErr != nil {
		t.Fatalf("phone QR: %v", artErr)
	}
	if !strings.Contains(out, phoneArt) {
		t.Fatalf("process did not print a QR whose payload is the pairing URL %s\n%s", pairURL, out)
	}
	if bareArt, bareErr := renderedQR(phoneURL); bareErr == nil && strings.Contains(out, bareArt) && bareArt != phoneArt {
		t.Fatalf("QR payload is the bare phone URL %s, want %s", phoneURL, pairURL)
	}

	if err := waitPhoneService(deadline, rc, phoneURL); err != nil {
		t.Fatalf("phone URL %s did not serve the PWA or /healthz: %v\n%s", phoneURL, err, rc.output())
	}

	cookie := pairOnPhone(t, deadline, phoneURL, code)
	projects := phoneURL + "/api/v1/projects"
	// 198.51.100.8 is TEST-NET-2: a foreign origin, not the laptop or the phone.
	foreignOrigin := "http://" + net.JoinHostPort("198.51.100.8", gotPort)
	assertProjectOrigin(t, deadline, projects, laptopURL, cookie, http.StatusBadRequest)
	assertProjectOrigin(t, deadline, projects, phoneURL, cookie, http.StatusBadRequest)
	assertProjectOrigin(t, deadline, projects, foreignOrigin, cookie, http.StatusForbidden)
}

func startupRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate startup_ux_test.go")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "Makefile")); err != nil {
		t.Fatalf("Makefile not found at %s: %v", root, err)
	}
	return root
}

type makeRule struct {
	recipe []string
}

func parseMakefile(text string) ([]string, map[string]*makeRule) {
	phony := []string{}
	rules := map[string]*makeRule{}
	var current []string
	for _, line := range makefileLogicalLines(text) {
		if strings.HasPrefix(line, "\t") {
			if len(current) == 0 {
				continue
			}
			cmd := strings.TrimSpace(stripMakeComment(strings.TrimPrefix(line, "\t")))
			if cmd == "" {
				continue
			}
			for _, name := range current {
				rules[name].recipe = append(rules[name].recipe, cmd)
			}
			continue
		}
		current = nil
		names, prereqs, ok := parseMakeRule(line)
		if !ok {
			continue
		}
		if len(names) == 1 && names[0] == ".PHONY" {
			phony = append(phony, prereqs...)
			continue
		}
		for _, name := range names {
			if rules[name] == nil {
				rules[name] = &makeRule{}
			}
		}
		current = names
	}
	return phony, rules
}

func parseMakeRule(line string) ([]string, []string, bool) {
	if strings.HasPrefix(line, "\t") {
		return nil, nil, false
	}
	code := strings.TrimSpace(stripMakeComment(line))
	if code == "" {
		return nil, nil, false
	}
	colon := strings.Index(code, ":")
	if colon <= 0 {
		return nil, nil, false
	}
	right := code[colon+1:]
	if strings.HasPrefix(right, "=") {
		return nil, nil, false
	}
	trimmedRight := strings.TrimLeft(right, " \t")
	if strings.HasPrefix(trimmedRight, "=") {
		return nil, nil, false
	}
	if strings.HasPrefix(right, ":") {
		rest := right[1:]
		if strings.HasPrefix(rest, "=") || strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=") {
			return nil, nil, false
		}
		right = rest
	}
	left := strings.TrimSpace(code[:colon])
	if left == "" || strings.Contains(left, "=") {
		return nil, nil, false
	}
	names := strings.Fields(left)
	if len(names) == 0 {
		return nil, nil, false
	}
	return names, strings.Fields(strings.TrimSpace(right)), true
}

func makefileLogicalLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	var b strings.Builder
	continued := false
	for _, line := range strings.Split(text, "\n") {
		if continued {
			b.WriteByte(' ')
			line = strings.TrimLeft(line, " \t")
		}
		trimmedRight := strings.TrimRight(line, " \t")
		if strings.HasSuffix(trimmedRight, `\`) && !strings.HasSuffix(trimmedRight, `\\`) {
			b.WriteString(strings.TrimSuffix(trimmedRight, `\`))
			continued = true
			continue
		}
		b.WriteString(line)
		out = append(out, b.String())
		b.Reset()
		continued = false
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

func stripMakeComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			if i+1 < len(line) {
				i++
			}
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

func makeWord(words []string, want string) bool {
	for _, word := range words {
		if word == want {
			return true
		}
	}
	return false
}

func recipeInvokesRoamUp(recipe, required, forbidden []string) bool {
	for _, line := range recipe {
		if fieldsInvokeRoamUp(strings.Fields(stripRecipePrefix(line)), required, forbidden) {
			return true
		}
	}
	return false
}

func stripRecipePrefix(line string) string {
	line = strings.TrimSpace(line)
	for line != "" {
		switch line[0] {
		case '@', '-', '+':
			line = strings.TrimSpace(line[1:])
		default:
			return line
		}
	}
	return line
}

func fieldsInvokeRoamUp(fields, required, forbidden []string) bool {
	roamAt := -1
	for i, field := range fields {
		if isRoamCommand(field) {
			roamAt = i
			break
		}
	}
	if roamAt < 0 {
		return false
	}
	sawUp := false
	flags := map[string]bool{}
	for _, field := range fields[roamAt+1:] {
		if field == "up" {
			sawUp = true
			continue
		}
		if strings.HasPrefix(field, "--") {
			flags[field] = true
		}
	}
	if !sawUp {
		return false
	}
	for _, flag := range required {
		if !flags[flag] {
			return false
		}
	}
	for _, flag := range forbidden {
		if flags[flag] {
			return false
		}
	}
	return true
}

func isRoamCommand(field string) bool {
	field = strings.Trim(field, `"'`)
	if field == "" || strings.Contains(field, "=") {
		return false
	}
	base := field
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ".exe")
	return base == "roam"
}

func pairingCode(out, phoneURL string) string {
	prefix := phoneURL + "/pair/"
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}

func pairOnPhone(t *testing.T, ctx context.Context, phoneURL, code string) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"code":%q,"device_name":"pocket-phone"}`, code)
	status, respBody, cookies, err := postWithOrigin(ctx, phoneURL+"/api/v1/pair", phoneURL, body, nil)
	if err != nil {
		t.Fatalf("POST %s/api/v1/pair: %v", phoneURL, err)
	}
	if status != http.StatusOK {
		t.Fatalf("POST %s/api/v1/pair status = %d, want 200 (body: %s)", phoneURL, status, respBody)
	}
	var payload struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal([]byte(respBody), &payload); err != nil {
		t.Fatalf("decode pair response: %v (body: %s)", err, respBody)
	}
	if payload.DeviceID == "" {
		t.Fatalf("pair response missing device_id (body: %s)", respBody)
	}
	for _, cookie := range cookies {
		if cookie.Name == auth.DeviceCookieName && cookie.Value != "" {
			return cookie
		}
	}
	t.Fatalf("pair response missing %s cookie", auth.DeviceCookieName)
	return nil
}

func assertProjectOrigin(t *testing.T, ctx context.Context, projectsURL, origin string, cookie *http.Cookie, want int) {
	t.Helper()
	status, body, _, err := postWithOrigin(ctx, projectsURL, origin, `{}`, cookie)
	if err != nil {
		t.Fatalf("POST %s Origin %s: %v", projectsURL, origin, err)
	}
	if status != want {
		t.Fatalf("POST %s Origin %s status = %d, want %d (body: %s)", projectsURL, origin, status, want, body)
	}
}

func waitPhoneService(ctx context.Context, rc *runningCmd, base string) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	var last error
	for {
		if code, exited := rc.result(); exited {
			return fmt.Errorf("exited %d before the phone URL served: %v", code, last)
		}
		last = phoneURLServes(ctx, base)
		if last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return last
		case <-rc.done:
			return fmt.Errorf("exited %d before the phone URL served: %v", rc.code, last)
		case <-ticker.C:
		}
	}
}

func phoneURLServes(ctx context.Context, base string) error {
	base = strings.TrimRight(base, "/")
	status, ctype, body, err := getLimited(ctx, base+"/healthz")
	if err == nil && status == http.StatusOK && strings.Contains(body, `"status":"ok"`) {
		return nil
	}
	healthDetail := fmt.Sprintf("GET /healthz status=%d type=%q err=%v body=%q", status, ctype, err, trimBody(body))
	status, ctype, body, err = getLimited(ctx, base+"/")
	if err == nil && status == http.StatusOK && looksLikePWA(body) {
		return nil
	}
	return fmt.Errorf("%s; GET / status=%d type=%q err=%v body=%q", healthDetail, status, ctype, err, trimBody(body))
}

func looksLikePWA(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "<!doctype html") || strings.Contains(lower, "<html")
}

func getLimited(ctx context.Context, url string) (int, string, string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer resp.Body.Close()
	buf, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(buf), readErr
}

func postWithOrigin(ctx context.Context, url, origin, body string, cookie *http.Cookie) (int, string, []*http.Cookie, error) {
	reqCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return 0, "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer resp.Body.Close()
	buf, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode, string(buf), resp.Cookies(), readErr
}

func trimBody(body string) string {
	body = strings.TrimSpace(body)
	if len(body) > 240 {
		return body[:240] + "..."
	}
	return body
}
