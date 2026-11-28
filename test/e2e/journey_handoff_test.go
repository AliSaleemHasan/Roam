package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
	"rsc.io/qr"
)

const (
	e2eOwner       = "owner@example.com"
	e2eAPIKeyEnv   = "ROAM_E2E_OPENAI_KEY"
	e2eAPIKey      = "sk-e2e-roam-secret-91ab"
	e2eGoal        = "e2e-goal-7f3a"
	e2eHandoffNote = "e2e-note-7f3a"
	e2eModel       = "handoff-model"
	e2eProvider    = "local-openai"
	deviceCookie   = "roam_device"
)

var (
	roamBin string
	fakeBin string

	pairURLPattern = regexp.MustCompile(`https?://127\.0\.0\.1:\d+/pair\?code=[A-Za-z0-9_-]+`)
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "roam-e2e-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	roamBin = filepath.Join(dir, "roam")
	fakeBin = filepath.Join(dir, "fake-agent")
	root := moduleRoot()
	if err := goBuild(root, roamBin, "./cmd/roam"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	if err := goBuild(root, fakeBin, "./testdata/fake-agent"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestJourneyHandoffRecoversEditInWorktree(t *testing.T) {
	root := moduleRoot()
	beforeCheckout := snapshotCheckout(t, root)
	t.Cleanup(func() {
		after := snapshotCheckout(t, root)
		if after != beforeCheckout {
			t.Errorf("launch checkout changed\nbefore:\n%s\nafter:\n%s", beforeCheckout, after)
		}
	})

	repo := t.TempDir()
	original := initFixtureRepo(t, repo)
	mock := newOpenAIMock()
	defer mock.Close()

	cfgDir := t.TempDir()
	writeDaemonConfig(t, cfgDir, repo, mock.URL(), []string{"--mode=acp", "--fail-after-edit=token_limit"})

	d := startDaemon(t, cfgDir)
	defer d.Stop()
	pairFromQR(t, d)

	projectID := createProject(t, d, repo)
	sessionID, worktree := createSession(t, d, projectID, e2eGoal)

	inputDone := make(chan apiResult, 1)
	go func() {
		inputDone <- d.call(http.MethodPost, "/api/v1/sessions/"+sessionID+"/input", map[string]string{
			"text": "apply the deterministic edit",
		}, 25*time.Second)
	}()

	permID := waitPermissionID(t, d, sessionID)
	approved := d.call(http.MethodPost, "/api/v1/sessions/"+sessionID+"/permission/"+permID, map[string]string{
		"decision": "allow",
	}, 10*time.Second)
	if approved.Status != http.StatusOK {
		t.Fatalf("approve stored permission %s from pending_permissions: status %d, want 200\n%s", permID, approved.Status, approved.Body)
	}

	waitTokenLimitEdit(t, d, sessionID, worktree)
	assertFixtureUntouched(t, repo, original)
	select {
	case <-inputDone:
	case <-time.After(5 * time.Second):
	}

	handoff := d.call(http.MethodPost, "/api/v1/sessions/"+sessionID+"/handoff", map[string]string{
		"target_agent_id": e2eProvider,
		"target_model_id": e2eModel,
		"note":            e2eHandoffNote,
	}, 20*time.Second)
	if handoff.Status != http.StatusAccepted {
		t.Fatalf("POST /handoff status = %d, want 202\n%s\nstderr:\n%s", handoff.Status, handoff.Body, tail(d.stderrText(), 2000))
	}

	body := mock.waitBody(t, 10*time.Second, func(raw string) bool {
		return strings.Contains(raw, e2eGoal) && strings.Contains(raw, "TOKEN_LIMIT") && strings.Contains(raw, e2eModel)
	})
	if !strings.Contains(body.auth, "Bearer "+e2eAPIKey) {
		t.Fatalf("handoff Authorization = %q, want bearer API key", body.auth)
	}
	view := waitSession(t, d, sessionID, func(v sessionView) bool {
		return v.Session.Status != "failed" && v.Session.Status != ""
	})
	if view.Session.Status == "failed" {
		t.Fatalf("session failed after handoff: %+v", view)
	}
	assertWorktreeEdit(t, worktree)
	assertFixtureUntouched(t, repo, original)
	if !strings.HasPrefix(filepath.Clean(worktree), filepath.Clean(cfgDir)) {
		t.Fatalf("worktree %s is not isolated under the daemon config dir", worktree)
	}
}

func TestWebSocketReconnectReplaysMissedEventsOnce(t *testing.T) {
	root := moduleRoot()
	beforeCheckout := snapshotCheckout(t, root)
	t.Cleanup(func() {
		after := snapshotCheckout(t, root)
		if after != beforeCheckout {
			t.Errorf("launch checkout changed\nbefore:\n%s\nafter:\n%s", beforeCheckout, after)
		}
	})

	repo := t.TempDir()
	initFixtureRepo(t, repo)
	cfgDir := t.TempDir()
	writeDaemonConfig(t, cfgDir, repo, "http://127.0.0.1:1/v1", []string{"--mode=acp"})

	d := startDaemon(t, cfgDir)
	defer d.Stop()
	pairFromQR(t, d)

	projectID := createProject(t, d, repo)
	sessionID, _ := createSession(t, d, projectID, "replay-goal")

	go func() {
		_ = d.call(http.MethodPost, "/api/v1/sessions/"+sessionID+"/input", map[string]string{
			"text": "start the edit",
		}, 20*time.Second)
	}()

	seen := waitFrames(t, d, sessionID, 0, func(frames []wsFrame) bool {
		return len(frames) > 0
	})
	lastID := maxFrameID(seen)
	if lastID <= 0 {
		t.Fatalf("websocket snapshot ids = %+v, want a positive last_event_id", frameIDs(seen))
	}

	stopped := d.call(http.MethodPost, "/api/v1/sessions/"+sessionID+"/stop", map[string]any{}, 15*time.Second)
	if stopped.Status != http.StatusOK {
		t.Fatalf("POST /stop status = %d, want 200\n%s\nstderr:\n%s", stopped.Status, stopped.Body, tail(d.stderrText(), 2000))
	}
	_ = waitSession(t, d, sessionID, func(v sessionView) bool {
		return v.Session.Status == "paused_resumable" || v.Session.Status == "failed" || v.Session.Status == "completed"
	})

	missed := readFrames(t, d, sessionID, lastID, 2*time.Second)
	if len(missed) == 0 {
		t.Fatalf("reconnect after=%d replayed no missed events; snapshot ids %v", lastID, frameIDs(seen))
	}
	assertReplayOnce(t, seen, missed, lastID)

	again := readFrames(t, d, sessionID, missed[len(missed)-1].ID, 500*time.Millisecond)
	if len(again) != 0 {
		t.Fatalf("reconnect after the last replayed id %d returned %d extra frames: %+v", missed[len(missed)-1].ID, len(again), frameIDs(again))
	}
}

type apiResult struct {
	Status int
	Header http.Header
	Body   string
}

type sessionView struct {
	Session struct {
		ID           string `json:"id"`
		Status       string `json:"status"`
		WorktreePath string `json:"worktree_path"`
		AgentID      string `json:"agent_id"`
		ModelID      string `json:"model_id"`
	} `json:"session"`
	LatestCheckpoint *struct {
		ID            string `json:"id"`
		FailureReason string `json:"failure_reason"`
	} `json:"latest_checkpoint"`
	PendingPermissions []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"pending_permissions"`
}

type wsFrame struct {
	Type       string          `json:"type"`
	ID         int64           `json:"id"`
	SessionID  string          `json:"session_id"`
	Permission json.RawMessage `json:"permission"`
	StatusBody json.RawMessage `json:"status"`
}

type daemon struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdout *lockedBuf
	stderr *lockedBuf
	done   chan struct{}
	base   string
	origin string
	cookie *http.Cookie
	bodies *lockedBuf
}

func startDaemon(t *testing.T, cfgDir string) *daemon {
	t.Helper()
	cmd := exec.Command(roamBin, "up", "--lan", "--owner", e2eOwner, "--config-dir", cfgDir)
	cmd.Env = daemonEnv(t)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout := &lockedBuf{}
	stderr := &lockedBuf{}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start roam: %v", err)
	}
	d := &daemon{
		t:      t,
		cmd:    cmd,
		stdout: stdout,
		stderr: stderr,
		done:   make(chan struct{}),
		bodies: &lockedBuf{},
	}
	go func() {
		_ = cmd.Wait()
		close(d.done)
	}()
	d.waitReady()
	return d
}

func (d *daemon) waitReady() {
	d.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var healthErr error
	for time.Now().Before(deadline) {
		if d.exited() {
			d.t.Fatalf("roam up exited before ready\nstdout:\n%s\nstderr:\n%s", d.stdout.String(), d.stderr.String())
		}
		pairURL := pairURLPattern.FindString(d.stdout.String())
		if pairURL != "" {
			base := pairURL[:strings.Index(pairURL, "/pair?")]
			healthErr = getHealth(base)
			if healthErr == nil {
				d.base = base
				d.origin = base
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	d.t.Fatalf("roam up did not become ready: %v\nstdout:\n%s\nstderr:\n%s", healthErr, d.stdout.String(), d.stderr.String())
}

func (d *daemon) exited() bool {
	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

func (d *daemon) Stop() {
	if d == nil || d.cmd == nil || d.cmd.Process == nil {
		return
	}
	select {
	case <-d.done:
		return
	default:
	}
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGINT)
	select {
	case <-d.done:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		<-d.done
	}
}

func (d *daemon) stderrText() string { return d.stderr.String() }

func pairFromQR(t *testing.T, d *daemon) {
	t.Helper()
	out := d.stdout.String()
	pairURL := pairURLPattern.FindString(out)
	if pairURL == "" {
		t.Fatalf("daemon stdout has no pairing URL\n%s", out)
	}
	art, err := qrArt(pairURL)
	if err != nil {
		t.Fatalf("encode pairing QR: %v", err)
	}
	if !strings.Contains(out, art) {
		t.Fatalf("daemon stdout QR does not encode %s", pairURL)
	}
	code := pairURL[strings.LastIndex(pairURL, "code=")+len("code="):]
	res := d.call(http.MethodPost, "/api/v1/pair", map[string]string{
		"code":        code,
		"device_name": "e2e-phone",
	}, 5*time.Second)
	if res.Status != http.StatusOK {
		t.Fatalf("pair via QR status = %d, want 200\n%s", res.Status, res.Body)
	}
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("pair response: %v\n%s", err, res.Body)
	}
	if body.DeviceID == "" || d.cookie == nil || d.cookie.Value == "" {
		t.Fatalf("pair response missing device id or %s cookie\n%s", deviceCookie, res.Body)
	}
}

func (d *daemon) call(method, path string, payload any, timeout time.Duration) apiResult {
	return d.callAs(method, path, payload, timeout, d.origin, d.cookie)
}

func (d *daemon) callAs(method, path string, payload any, timeout time.Duration, origin string, cookie *http.Cookie) apiResult {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			d.t.Fatalf("encode %s %s: %v", method, path, err)
		}
		body = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, d.base+path, body)
	if err != nil {
		d.t.Fatalf("request %s %s: %v", method, path, err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("e2e-%d", time.Now().UnixNano()))
	}
	if origin != "" && method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return apiResult{Status: 0, Body: err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	d.bodies.Write(raw)
	if path == "/api/v1/pair" && resp.StatusCode == http.StatusOK {
		for _, c := range resp.Cookies() {
			if c.Name == deviceCookie {
				d.cookie = c
			}
		}
	}
	return apiResult{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: string(raw)}
}

func createProject(t *testing.T, d *daemon, repo string) string {
	t.Helper()
	res := d.call(http.MethodPost, "/api/v1/projects", map[string]any{
		"name":     "fixture",
		"path":     repo,
		"init_git": false,
	}, 10*time.Second)
	if res.Status != http.StatusCreated {
		t.Fatalf("create project status = %d, want 201\n%s\nstderr:\n%s", res.Status, res.Body, tail(d.stderrText(), 2000))
	}
	var body struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil || body.Project.ID == "" {
		t.Fatalf("create project response: %v\n%s", err, res.Body)
	}
	return body.Project.ID
}

func createSession(t *testing.T, d *daemon, projectID, goal string) (string, string) {
	t.Helper()
	res := d.call(http.MethodPost, "/api/v1/sessions", map[string]any{
		"project_id":     projectID,
		"agent_id":       "fake",
		"model_id":       "fake-model",
		"use_worktree":   true,
		"initial_prompt": goal,
	}, 15*time.Second)
	if res.Status != http.StatusCreated {
		t.Fatalf("create session status = %d, want 201\n%s\nstderr:\n%s", res.Status, res.Body, tail(d.stderrText(), 2000))
	}
	var body struct {
		Session struct {
			ID           string `json:"id"`
			WorktreePath string `json:"worktree_path"`
		} `json:"session"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil || body.Session.ID == "" {
		t.Fatalf("create session response: %v\n%s", err, res.Body)
	}
	return body.Session.ID, body.Session.WorktreePath
}

func waitPermissionID(t *testing.T, d *daemon, sessionID string) string {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	var last sessionView
	var frames []wsFrame
	var offered []string
	seen := map[string]struct{}{}
	for time.Now().Before(deadline) {
		last = getSession(t, d, sessionID)
		if id := storedPermissionID(last); id != "" {
			return id
		}
		frames = readFrames(t, d, sessionID, 0, 250*time.Millisecond)
		for _, fr := range frames {
			id := permissionID(fr)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			offered = append(offered, id)
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("permission prompt was never stored; event stream offered %v but pending_permissions=%v status=%s frames=%v\nstderr:\n%s",
		offered, last.PendingPermissions, last.Session.Status, frameIDs(frames), tail(d.stderrText(), 2000))
	return ""
}

func storedPermissionID(view sessionView) string {
	for _, perm := range view.PendingPermissions {
		if perm.ID != "" && (perm.Status == "" || perm.Status == "pending") {
			return perm.ID
		}
	}
	return ""
}

func waitTokenLimitEdit(t *testing.T, d *daemon, sessionID, worktree string) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	var last sessionView
	for time.Now().Before(deadline) {
		last = getSession(t, d, sessionID)
		reason := ""
		if last.LatestCheckpoint != nil {
			reason = last.LatestCheckpoint.FailureReason
		}
		if last.Session.Status == "paused_resumable" && strings.Contains(reason, "TOKEN_LIMIT") && editPresent(worktree) {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	reason := ""
	if last.LatestCheckpoint != nil {
		reason = last.LatestCheckpoint.FailureReason
	}
	t.Fatalf("session did not checkpoint TOKEN_LIMIT with the tracked and untracked edit; status=%s reason=%q worktree=%s edit=%v\nstderr:\n%s",
		last.Session.Status, reason, worktree, editPresent(worktree), tail(d.stderrText(), 2000))
}

func waitSession(t *testing.T, d *daemon, sessionID string, ready func(sessionView) bool) sessionView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last sessionView
	for time.Now().Before(deadline) {
		last = getSession(t, d, sessionID)
		if ready(last) {
			return last
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("session %s did not reach the expected state: %+v", sessionID, last)
	return last
}

func getSession(t *testing.T, d *daemon, sessionID string) sessionView {
	t.Helper()
	res := d.call(http.MethodGet, "/api/v1/sessions/"+sessionID, nil, 5*time.Second)
	if res.Status != http.StatusOK {
		t.Fatalf("GET session status = %d, want 200\n%s", res.Status, res.Body)
	}
	var view sessionView
	if err := json.Unmarshal([]byte(res.Body), &view); err != nil {
		t.Fatalf("decode session: %v\n%s", err, res.Body)
	}
	return view
}

func assertWorktreeEdit(t *testing.T, worktree string) {
	t.Helper()
	if !editPresent(worktree) {
		readme, _ := os.ReadFile(filepath.Join(worktree, "README.md"))
		untracked, _ := os.ReadFile(filepath.Join(worktree, "fake-agent-untracked.txt"))
		t.Fatalf("worktree edit incomplete\nREADME:\n%s\nuntracked:\n%s", readme, untracked)
	}
}

func editPresent(worktree string) bool {
	readme, err := os.ReadFile(filepath.Join(worktree, "README.md"))
	if err != nil || !strings.Contains(string(readme), "fake-agent edit (acp-1)") {
		return false
	}
	untracked, err := os.ReadFile(filepath.Join(worktree, "fake-agent-untracked.txt"))
	return err == nil && strings.Contains(string(untracked), "generated by fake-agent (acp-1)")
}

func assertFixtureUntouched(t *testing.T, repo, original string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(repo, "README.md"))
	if err != nil {
		t.Fatalf("read fixture README: %v", err)
	}
	if string(got) != original {
		t.Fatalf("fixture checkout README changed\nwant:\n%s\ngot:\n%s", original, got)
	}
	if _, err := os.Stat(filepath.Join(repo, "fake-agent-untracked.txt")); !os.IsNotExist(err) {
		t.Fatalf("fixture checkout contains fake-agent-untracked.txt")
	}
	status := snapshotCheckout(t, repo)
	if strings.TrimSpace(status) != "" {
		t.Fatalf("fixture checkout dirty:\n%s", status)
	}
}

func waitFrames(t *testing.T, d *daemon, sessionID string, after int64, ready func([]wsFrame) bool) []wsFrame {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	var last []wsFrame
	var lastErr error
	for time.Now().Before(deadline) {
		frames, err := collectFrames(d, sessionID, after, 300*time.Millisecond)
		last = frames
		lastErr = err
		if err == nil && ready(frames) {
			return frames
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("websocket frames after=%d not ready: %v ids=%v", after, lastErr, frameIDs(last))
	return nil
}

func readFrames(t *testing.T, d *daemon, sessionID string, after int64, idle time.Duration) []wsFrame {
	t.Helper()
	frames, err := collectFrames(d, sessionID, after, idle)
	if err != nil {
		t.Fatalf("websocket after=%d: %v", after, err)
	}
	return frames
}

func collectFrames(d *daemon, sessionID string, after int64, idle time.Duration) ([]wsFrame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), idle+2*time.Second)
	defer cancel()
	header := http.Header{}
	header.Set("Origin", d.origin)
	if d.cookie != nil {
		header.Set("Cookie", d.cookie.Name+"="+d.cookie.Value)
	}
	conn, resp, err := websocket.Dial(ctx, strings.Replace(d.base, "http", "ws", 1)+"/ws?session_id="+sessionID+"&after="+fmt.Sprint(after), &websocket.DialOptions{
		HTTPHeader: header,
	})
	if err != nil {
		status := 0
		detail := ""
		if resp != nil {
			status = resp.StatusCode
			raw, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			detail = string(raw)
			d.bodies.Write(raw)
		}
		return nil, fmt.Errorf("status %d: %v %s", status, err, detail)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	var frames []wsFrame
	for {
		readCtx, readCancel := context.WithTimeout(context.Background(), idle)
		_, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			return frames, nil
		}
		var fr wsFrame
		if err := json.Unmarshal(data, &fr); err != nil {
			return frames, fmt.Errorf("unmarshal frame %s: %w", data, err)
		}
		frames = append(frames, fr)
	}
}

func assertReplayOnce(t *testing.T, seen, missed []wsFrame, after int64) {
	t.Helper()
	seenIDs := map[int64]struct{}{}
	for _, fr := range seen {
		if fr.ID > 0 {
			seenIDs[fr.ID] = struct{}{}
		}
	}
	prev := after
	got := map[int64]struct{}{}
	for i, fr := range missed {
		if fr.ID <= after {
			t.Fatalf("replayed frame %d id %d is not after %d", i, fr.ID, after)
		}
		if _, dup := got[fr.ID]; dup {
			t.Fatalf("replayed duplicate id %d", fr.ID)
		}
		got[fr.ID] = struct{}{}
		if _, already := seenIDs[fr.ID]; already {
			t.Fatalf("replayed id %d that was already delivered before disconnect", fr.ID)
		}
		if fr.ID != prev+1 {
			t.Fatalf("replay gap: id %d follows %d", fr.ID, prev)
		}
		if fr.SessionID == "" || fr.Type == "" {
			t.Fatalf("replayed frame missing type or session id: %+v", fr)
		}
		prev = fr.ID
	}
}

func permissionID(fr wsFrame) string {
	if len(fr.Permission) == 0 {
		return ""
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(fr.Permission, &body); err != nil {
		return ""
	}
	return body.ID
}

func frameIDs(frames []wsFrame) []int64 {
	ids := make([]int64, len(frames))
	for i, fr := range frames {
		ids[i] = fr.ID
	}
	return ids
}

func maxFrameID(frames []wsFrame) int64 {
	var max int64
	for _, fr := range frames {
		if fr.ID > max {
			max = fr.ID
		}
	}
	return max
}

type openAIMock struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls []mockCall
}

type mockCall struct {
	raw  string
	auth string
}

func newOpenAIMock() *openAIMock {
	m := &openAIMock{}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.calls = append(m.calls, mockCall{raw: string(raw), auth: r.Header.Get("Authorization")})
		m.mu.Unlock()
		if !strings.Contains(r.URL.Path, "chat/completions") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"edit complete\"},\"finish_reason\":\"stop\"}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}))
	return m
}

func (m *openAIMock) URL() string { return m.srv.URL }

func (m *openAIMock) Close() { m.srv.Close() }

func (m *openAIMock) waitBody(t *testing.T, timeout time.Duration, match func(string) bool) mockCall {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		calls := append([]mockCall(nil), m.calls...)
		m.mu.Unlock()
		for _, call := range calls {
			if match(call.raw) {
				return call
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	parts := make([]string, len(m.calls))
	for i, call := range m.calls {
		parts[i] = fmt.Sprintf("auth=%q body=%s", call.auth, call.raw)
	}
	t.Fatalf("mock OpenAI server did not receive a handoff chat completion containing the goal, TOKEN_LIMIT, and model\ncalls:\n%s", strings.Join(parts, "\n"))
	return mockCall{}
}

func writeDaemonConfig(t *testing.T, cfgDir, repo, openAIBase string, agentArgs []string) {
	t.Helper()
	writeFile(t, filepath.Join(cfgDir, "config.yaml"), fmt.Sprintf("workspace_roots:\n  - %s\ndefaults:\n  agent_id: fake\n  provider_id: %s\n  model_id: %s\n", repo, e2eProvider, e2eModel))
	args := make([]string, len(agentArgs))
	for i, arg := range agentArgs {
		args[i] = "      - " + arg + "\n"
	}
	writeFile(t, filepath.Join(cfgDir, "agents.yaml"), fmt.Sprintf("agents:\n  - id: fake\n    protocol: acp\n    command: %s\n    args:\n%s", fakeBin, strings.Join(args, "")))
	base := strings.TrimRight(openAIBase, "/") + "/v1"
	writeFile(t, filepath.Join(cfgDir, "providers.yaml"), fmt.Sprintf("providers:\n  - id: %s\n    base_url: %s\n    api_key_env: %s\n    models:\n      - %s\n", e2eProvider, base, e2eAPIKeyEnv, e2eModel))
}

func initFixtureRepo(t *testing.T, dir string) string {
	t.Helper()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.email", "e2e@example.com")
	git(t, dir, "config", "user.name", "e2e")
	original := "# fixture\n"
	writeFile(t, filepath.Join(dir, "README.md"), original)
	git(t, dir, "add", "README.md")
	git(t, dir, "commit", "-m", "init")
	return original
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func snapshotCheckout(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	return string(out)
}

func qrArt(pairURL string) (string, error) {
	code, err := qr.Encode(pairURL, qr.M)
	if err != nil {
		return "", err
	}
	const quiet = 4
	side := code.Size + quiet*2
	var b strings.Builder
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			if code.Black(x-quiet, y-quiet) {
				b.WriteString("██")
			} else {
				b.WriteString("  ")
			}
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func daemonEnv(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, e2eAPIKeyEnv+"=") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "HOME="+home, e2eAPIKeyEnv+"="+e2eAPIKey)
	return env
}

func goBuild(dir, out, pkg string) error {
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Dir = dir
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build %s: %w\n%s", pkg, err, raw)
	}
	return nil
}

func moduleRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("module root")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func getHealth(base string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz %d", resp.StatusCode)
	}
	return nil
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
