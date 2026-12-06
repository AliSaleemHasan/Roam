package server_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"
)

// bridgeChildSource is a PTY child that prints TIOCGWINSZ and the exact bytes
// it reads. Raw mode is required: the default PTY line discipline turns CR
// into LF and swallows Ctrl+C, which would hide the bridge contract.
const bridgeChildSource = `package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type winSize struct {
	Row, Col, X, Y uint16
}

var outMu sync.Mutex

func emit(format string, args ...any) {
	outMu.Lock()
	fmt.Fprintf(os.Stdout, format, args...)
	outMu.Unlock()
}

func reportSize() {
	outMu.Lock()
	defer outMu.Unlock()
	var ws winSize
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(os.Stdin.Fd()), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		fmt.Fprintf(os.Stdout, "WINSZ error=%v\n", errno)
		return
	}
	fmt.Fprintf(os.Stdout, "WINSZ rows=%d cols=%d\n", ws.Row, ws.Col)
}

func makeRaw(fd int) error {
	var old syscall.Termios
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&old)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	_, _, errno = syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&raw)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func main() {
	fd := int(os.Stdin.Fd())
	if err := makeRaw(fd); err != nil {
		emit("RAW_FAIL %v\n", err)
		os.Exit(1)
	}
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			reportSize()
		}
	}()
	reportSize()
	go func() {
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for range tick.C {
			reportSize()
		}
	}()
	buf := make([]byte, 256)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			emit("BYTES %s\n", hex.EncodeToString(buf[:n]))
		}
		if err != nil {
			os.Exit(0)
		}
	}
}
`

var (
	bridgeChildOnce sync.Once
	bridgeChildBin  string
	bridgeChildErr  error
)

func bridgeChildBinary(t *testing.T) string {
	t.Helper()
	bridgeChildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "roam-pty-child-")
		if err != nil {
			bridgeChildErr = err
			return
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(bridgeChildSource), 0o644); err != nil {
			bridgeChildErr = err
			return
		}
		initCmd := exec.Command("go", "mod", "init", "bridgechild")
		initCmd.Dir = dir
		if out, err := initCmd.CombinedOutput(); err != nil {
			bridgeChildErr = fmt.Errorf("go mod init: %w\n%s", err, out)
			return
		}
		bin := filepath.Join(dir, "child")
		build := exec.Command("go", "build", "-o", bin, ".")
		build.Dir = dir
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			bridgeChildErr = fmt.Errorf("go build: %w\n%s", err, out)
			return
		}
		bridgeChildBin = bin
	})
	if bridgeChildErr != nil {
		t.Fatalf("build PTY child: %v", bridgeChildErr)
	}
	return bridgeChildBin
}

type bridgeHarness struct {
	t       *testing.T
	st      *store.SQLiteStore
	eng     *session.SessionEngine
	adapter *agent.PTYAdapter
	srv     *httptest.Server
	cookie  *http.Cookie
	client  *http.Client
}

func startBridgeHarness(t *testing.T) *bridgeHarness {
	t.Helper()
	child := bridgeChildBinary(t)
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	root := t.TempDir()
	projectPath := filepath.Join(root, "proj")
	if err := os.Mkdir(projectPath, 0o755); err != nil {
		_ = st.Close()
		t.Fatalf("mkdir project: %v", err)
	}
	if err := st.CreateProject(ctx, store.Project{
		ID:        "proj-bridge",
		Name:      "Bridge",
		Path:      projectPath,
		UpdatedAt: 1,
	}); err != nil {
		_ = st.Close()
		t.Fatalf("CreateProject: %v", err)
	}

	adapter := agent.NewPTYAdapter(agent.PTYConfig{
		Agent: config.AgentSpec{
			ID:       "pty-child",
			Protocol: config.ProtocolPTY,
			Command:  child,
			Models:   []string{"bridge"},
		},
		StripANSI: false,
	})
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:     st,
		Leases:    vcs.NewWriterLease(),
		Providers: map[string]agent.AgentProvider{"pty-child": adapter},
	})
	pairing, err := auth.NewPairingService(auth.PairingConfig{Store: st, InsecureCookie: true})
	if err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("NewPairingService: %v", err)
	}
	whois := &stubWhoIsClient{identity: transport.WhoIsIdentity{LoginName: wsOwner}}
	router, err := server.NewRouter(server.RouterConfig{
		Store:             st,
		WhoIs:             whois,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
		MountAPI: func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          st,
				Engine:         eng,
				WorkspaceRoots: []string{root},
				Git:            vcs.NewGitDriver(),
				Agents: []config.AgentSpec{{
					ID:       "pty-child",
					Protocol: config.ProtocolPTY,
					Command:  child,
					Models:   []string{"bridge"},
				}},
			})
		},
	})
	if err != nil {
		_ = eng.Close(ctx)
		_ = st.Close()
		t.Fatalf("NewRouter: %v", err)
	}
	hub := server.NewWSHub(server.WSHubConfig{
		Store:             st,
		Engine:            eng,
		WhoIs:             whois,
		OwnerLogin:        wsOwner,
		Pairing:           pairing,
		AllowedOriginHost: wsOriginHost,
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			hub.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	}))
	h := &bridgeHarness{
		t:       t,
		st:      st,
		eng:     eng,
		adapter: adapter,
		srv:     srv,
		cookie:  pairTestDevice(t, pairing),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
	t.Cleanup(h.close)
	return h
}

func (h *bridgeHarness) close() {
	h.srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = h.eng.Close(ctx)
	_ = h.st.Close()
}

func (h *bridgeHarness) postJSON(t *testing.T, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", wsOrigin)
	req.Header.Set("Cookie", h.cookie.Name+"="+h.cookie.Value)
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST %s: %v", path, err)
	}
	return resp.StatusCode, string(raw)
}

func (h *bridgeHarness) createSession(t *testing.T) string {
	t.Helper()
	status, body := h.postJSON(t, "/api/v1/sessions", `{"project_id":"proj-bridge","agent_id":"pty-child","model_id":"bridge","use_worktree":false}`)
	if status != http.StatusCreated {
		t.Fatalf("POST /api/v1/sessions status=%d, want 201; body %s", status, body)
	}
	var payload struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode create session: %v; body %s", err, body)
	}
	if payload.Session.ID == "" {
		t.Fatalf("create session returned empty id; body %s", body)
	}
	return payload.Session.ID
}

func (h *bridgeHarness) dial(t *testing.T, sessionID string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/ws?session_id=" + sessionID + "&after=0"
	conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Origin": {wsOrigin},
			"Cookie": {h.cookie.Name + "=" + h.cookie.Value},
		},
	})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial /ws session %s: status %d: %v", sessionID, status, err)
	}
	conn.SetReadLimit(1 << 20)
	go func() {
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	return conn
}

type terminalWatch struct {
	mu    sync.Mutex
	parts map[int64]string
	stop  func()
}

func (h *bridgeHarness) watch(t *testing.T, sessionID string) *terminalWatch {
	t.Helper()
	ch, unsub, err := h.eng.Subscribe(sessionID)
	if err != nil {
		t.Fatalf("Subscribe(%s): %v", sessionID, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &terminalWatch{parts: make(map[int64]string), stop: func() {
		cancel()
		unsub()
	}}
	t.Cleanup(w.stop)
	go func() {
		for ev := range ch {
			if ev.Event.Type == agent.EventChunk && ev.Event.Chunk != nil {
				w.add(ev.Seq, ev.Event.Chunk.Text)
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		var after int64
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				events, err := h.st.ListEventsAfter(context.Background(), sessionID, after, 500)
				if err != nil {
					continue
				}
				for _, ev := range events {
					if ev.ID > after {
						after = ev.ID
					}
					if ev.Kind != string(agent.EventChunk) {
						continue
					}
					var chunk struct {
						Text string `json:"text"`
					}
					if err := json.Unmarshal([]byte(ev.PayloadJSON), &chunk); err != nil {
						continue
					}
					w.add(ev.Seq, chunk.Text)
				}
			}
		}
	}()
	return w
}

func (w *terminalWatch) add(seq int64, text string) {
	if text == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.parts[seq]; exists {
		return
	}
	w.parts[seq] = text
}

func (w *terminalWatch) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	seqs := make([]int64, 0, len(w.parts))
	for seq := range w.parts {
		seqs = append(seqs, seq)
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	var b strings.Builder
	for _, seq := range seqs {
		b.WriteString(w.parts[seq])
	}
	return b.String()
}

var (
	winsizePattern = regexp.MustCompile(`WINSZ rows=(\d+) cols=(\d+)`)
	bytesPattern   = regexp.MustCompile(`BYTES ([0-9a-f]+)`)
)

func parseWinsize(text string, first bool) (rows, cols int, ok bool) {
	matches := winsizePattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return 0, 0, false
	}
	chosen := matches[0]
	if !first {
		chosen = matches[len(matches)-1]
	}
	rows, errR := strconv.Atoi(chosen[1])
	cols, errC := strconv.Atoi(chosen[2])
	if errR != nil || errC != nil {
		return 0, 0, false
	}
	return rows, cols, true
}

func (w *terminalWatch) waitWinsize(timeout time.Duration, first bool) (int, int, bool) {
	deadline := time.Now().Add(timeout)
	for {
		rows, cols, ok := parseWinsize(w.text(), first)
		if ok {
			return rows, cols, true
		}
		if time.Now().After(deadline) {
			return 0, 0, false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *terminalWatch) waitLatestSize(rows, cols int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		gotRows, gotCols, ok := parseWinsize(w.text(), false)
		if ok && gotRows == rows && gotCols == cols {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *terminalWatch) inputBytes() []byte {
	var out []byte
	for _, match := range bytesPattern.FindAllStringSubmatch(w.text(), -1) {
		decoded, err := hex.DecodeString(match[1])
		if err != nil {
			continue
		}
		out = append(out, decoded...)
	}
	return out
}

func (w *terminalWatch) awaitBytes(after int, want []byte, timeout time.Duration) []byte {
	deadline := time.Now().Add(timeout)
	for {
		got := w.inputBytes()
		if after > len(got) {
			after = len(got)
		}
		fresh := got[after:]
		if len(fresh) >= len(want) {
			return fresh
		}
		if time.Now().After(deadline) {
			return fresh
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func withInputRaw(text string, raw bool) (agent.Input, error) {
	in := agent.Input{Text: text}
	field := reflect.ValueOf(&in).Elem().FieldByName("Raw")
	if !field.IsValid() || field.Kind() != reflect.Bool || !field.CanSet() {
		return in, fmt.Errorf("agent.Input has no settable Raw field, so raw keystrokes cannot be forwarded separately from a CR-terminated prompt")
	}
	field.SetBool(raw)
	return in, nil
}

func quoteBytes(b []byte) string {
	return strconv.Quote(string(b))
}

func TestPTYBridge_StartsAt32x100AndResizesWithinBounds(t *testing.T) {
	h := startBridgeHarness(t)
	sessionID := h.createSession(t)
	watch := h.watch(t, sessionID)

	rows, cols, ok := watch.waitWinsize(3*time.Second, true)
	if !ok {
		t.Fatalf("PTY child never reported a winsize (output %q)", watch.text())
	}
	if strings.Contains(watch.text(), "RAW_FAIL") {
		t.Fatalf("PTY child could not enter raw mode; output %q", watch.text())
	}

	var problems []string
	if rows != 32 || cols != 100 {
		problems = append(problems, fmt.Sprintf("PTY started at %d×%d, want default 32×100", rows, cols))
	}

	resizePath := "/api/v1/sessions/" + sessionID + "/resize"
	for _, body := range []string{
		`{"rows":0,"cols":100}`,
		`{"rows":32,"cols":501}`,
	} {
		status, resp := h.postJSON(t, resizePath, body)
		if status != http.StatusBadRequest {
			problems = append(problems, fmt.Sprintf("POST %s %s status=%d, want 400; body %s", resizePath, body, status, strings.TrimSpace(resp)))
		}
	}
	time.Sleep(350 * time.Millisecond)
	if gotRows, gotCols, sizeOK := parseWinsize(watch.text(), false); sizeOK && (gotRows != rows || gotCols != cols) {
		problems = append(problems, fmt.Sprintf("rejected resize changed the PTY from %d×%d to %d×%d", rows, cols, gotRows, gotCols))
	}

	status, resp := h.postJSON(t, resizePath, `{"rows":40,"cols":120}`)
	if status != http.StatusNoContent {
		problems = append(problems, fmt.Sprintf("POST %s {rows:40,cols:120} status=%d, want 204; body %s", resizePath, status, strings.TrimSpace(resp)))
	} else if !watch.waitLatestSize(40, 120, 2*time.Second) {
		gotRows, gotCols, _ := parseWinsize(watch.text(), false)
		problems = append(problems, fmt.Sprintf("POST resize returned 204 but the PTY is %d×%d, want 40×120", gotRows, gotCols))
	}

	conn := h.dial(t, sessionID)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeCtx, writeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	err := wsjson.Write(writeCtx, conn, map[string]any{
		"type": "terminal.resize",
		"rows": 24,
		"cols": 80,
	})
	writeCancel()
	if err != nil {
		problems = append(problems, fmt.Sprintf("WS terminal.resize write: %v", err))
	} else if !watch.waitLatestSize(24, 80, 2*time.Second) {
		gotRows, gotCols, _ := parseWinsize(watch.text(), false)
		problems = append(problems, fmt.Sprintf("WS terminal.resize left the PTY at %d×%d, want 24×80", gotRows, gotCols))
	}

	beforeRows, beforeCols, _ := parseWinsize(watch.text(), false)
	badCtx, badCancel := context.WithTimeout(context.Background(), 2*time.Second)
	err = wsjson.Write(badCtx, conn, map[string]any{
		"type": "terminal.resize",
		"rows": 0,
		"cols": 80,
	})
	badCancel()
	if err != nil {
		problems = append(problems, fmt.Sprintf("WS terminal.resize out-of-range write: %v", err))
	} else {
		time.Sleep(350 * time.Millisecond)
		gotRows, gotCols, sizeOK := parseWinsize(watch.text(), false)
		if sizeOK && (gotRows != beforeRows || gotCols != beforeCols) {
			problems = append(problems, fmt.Sprintf("WS terminal.resize rows=0 changed the PTY from %d×%d to %d×%d", beforeRows, beforeCols, gotRows, gotCols))
		}
	}

	if len(problems) > 0 {
		t.Fatalf("real terminal resize behavior is missing:\n- %s", strings.Join(problems, "\n- "))
	}
}

func TestPTYBridge_SubmitsPromptWithCRAndForwardsRawKeystrokes(t *testing.T) {
	h := startBridgeHarness(t)
	sessionID := h.createSession(t)
	watch := h.watch(t, sessionID)
	if _, _, ok := watch.waitWinsize(3*time.Second, true); !ok {
		t.Fatalf("PTY child never reported a winsize (output %q)", watch.text())
	}
	if strings.Contains(watch.text(), "RAW_FAIL") {
		t.Fatalf("PTY child could not enter raw mode; output %q", watch.text())
	}

	var problems []string
	prompt := "hello-prompt"
	wantPrompt := []byte(prompt + "\r")
	cursor := len(watch.inputBytes())
	submitted, rawErr := withInputRaw(prompt, false)
	if rawErr != nil {
		submitted = agent.Input{Text: prompt}
	}
	if err := h.eng.SendInput(context.Background(), sessionID, submitted); err != nil {
		problems = append(problems, fmt.Sprintf("SendInput Raw:false: %v", err))
	} else {
		got := watch.awaitBytes(cursor, wantPrompt, 2*time.Second)
		if !bytesEqual(got, wantPrompt) {
			problems = append(problems, fmt.Sprintf("SendInput Raw:false wrote %s, want %s", quoteBytes(got), quoteBytes(wantPrompt)))
		}
	}

	// Enter, Esc, Ctrl+C, Up. Enter is not last: a non-raw writer appends a
	// terminator unless the text already ends in CR or LF.
	rawKeys := "\r\x1b\x03\x1b[A"
	rawInput, err := withInputRaw(rawKeys, true)
	if err != nil {
		problems = append(problems, err.Error())
	} else {
		cursor = len(watch.inputBytes())
		if err := h.eng.SendInput(context.Background(), sessionID, rawInput); err != nil {
			problems = append(problems, fmt.Sprintf("SendInput Raw:true: %v", err))
		} else {
			got := watch.awaitBytes(cursor, []byte(rawKeys), 2*time.Second)
			if !bytesEqual(got, []byte(rawKeys)) {
				problems = append(problems, fmt.Sprintf("SendInput Raw:true wrote %s, want raw Enter/Esc/Ctrl+C/Up %s", quoteBytes(got), quoteBytes([]byte(rawKeys))))
			}
		}
	}

	conn := h.dial(t, sessionID)
	defer conn.Close(websocket.StatusNormalClosure, "")
	cursor = len(watch.inputBytes())
	writeCtx, writeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	err = wsjson.Write(writeCtx, conn, map[string]any{
		"type": "terminal.input",
		"data": rawKeys,
	})
	writeCancel()
	if err != nil {
		problems = append(problems, fmt.Sprintf("WS terminal.input write: %v", err))
	} else {
		got := watch.awaitBytes(cursor, []byte(rawKeys), 2*time.Second)
		if !bytesEqual(got, []byte(rawKeys)) {
			problems = append(problems, fmt.Sprintf("WS terminal.input wrote %s, want raw Enter/Esc/Ctrl+C/Up %s", quoteBytes(got), quoteBytes([]byte(rawKeys))))
		}
	}

	if len(problems) > 0 {
		t.Fatalf("real terminal input behavior is missing:\n- %s", strings.Join(problems, "\n- "))
	}
}

func bytesEqual(got, want []byte) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
