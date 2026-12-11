package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testProviderID = "roam-runner-cli"
	testModelID    = "cli-test-model"
	modelPrefix    = "model-says:"

	// Live PATH agents make discovery non-deterministic. The child gets an empty PATH.
	runDeadline = 30 * time.Second
)

func TestDiscoverJSON(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-roam")
	stdout, stderr, code := runCLI(t, "", runDeadline,
		"discover", "--json", "--config-dir", missing, "--timeout", "5s")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	doc := decodeOneObject(t, stdout)
	if got := jsonStringField(t, doc, "schema_version"); got != "1" {
		t.Fatalf("schema_version = %#v, want \"1\"", doc["schema_version"])
	}
	requireJSONArray(t, doc, "agents")
	requireJSONArray(t, doc, "providers")
	assertJSONNotOnStderr(t, stdout, stderr)
}

func TestRunJSON(t *testing.T) {
	const prompt = "prompt-for-json"
	const want = "runner-fixed-output-7c2e"
	srv := newChatServer(t, chatFixed(want))
	dir := writeProviderConfig(t, srv.URL+"/v1")

	stdout, stderr, code := runCLI(t, "", runDeadline, runArgs(dir, prompt, "--json")...)
	if code != 0 {
		t.Fatalf("completed run exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	doc := decodeOneObject(t, stdout)
	assertRunSummary(t, doc, testProviderID, testModelID, "completed", want)
	assertJSONNotOnStderr(t, stdout, stderr)
	if srv.hits.Load() == 0 {
		t.Fatal("run --json exited 0 without calling the agent")
	}
}

func TestRunStream(t *testing.T) {
	const prompt = "prompt-for-stream"
	const want = "runner-stream-output-7c2e"
	srv := newChatServer(t, chatFixed(want))
	dir := writeProviderConfig(t, srv.URL+"/v1")

	stdout, stderr, code := runCLI(t, "", runDeadline, runArgs(dir, prompt, "--stream")...)
	if code != 0 {
		t.Fatalf("stream exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	lines := ndjsonLines(t, stdout)
	if len(lines) < 2 {
		t.Fatalf("stdout lines = %d, want NDJSON events plus a result line\n%s", len(lines), stdout)
	}
	var chunks strings.Builder
	chunkCount := 0
	for _, line := range lines[:len(lines)-1] {
		ev := decodeObjectLine(t, line)
		switch jsonStringField(t, ev, "type") {
		case "event.chunk":
			chunk, _ := ev["chunk"].(map[string]any)
			if chunk == nil {
				t.Fatalf("event.chunk missing chunk object: %s", line)
			}
			stream := jsonStringField(t, chunk, "stream")
			if stream != "assistant" && stream != "agent" {
				t.Fatalf("chunk stream = %q, want assistant or agent", stream)
			}
			chunks.WriteString(jsonStringField(t, chunk, "text"))
			chunkCount++
		case "event.status", "event.error", "event.block", "event.permission":
		default:
			t.Fatalf("non-event log line on stdout: %s", line)
		}
	}
	if chunkCount < 1 {
		t.Fatalf("stream wrote no event.chunk lines\n%s", stdout)
	}
	if chunks.String() != want {
		t.Fatalf("chunk text = %q, want %q", chunks.String(), want)
	}
	last := decodeObjectLine(t, lines[len(lines)-1])
	if got := jsonStringField(t, last, "type"); got != "event.result" {
		t.Fatalf("last line type = %q, want event.result\n%s", got, lines[len(lines)-1])
	}
	assertRunSummary(t, resultSummary(last), testProviderID, testModelID, "completed", want)
	assertJSONNotOnStderr(t, stdout, stderr)
	if strings.Contains(stderr, `"event.chunk"`) || strings.Contains(stderr, `"event.result"`) {
		t.Fatalf("NDJSON leaked onto stderr: %s", stderr)
	}
	if srv.hits.Load() == 0 {
		t.Fatal("run --stream exited 0 without calling the agent")
	}
}

func TestExitCodes(t *testing.T) {
	t.Run("invalid flags", func(t *testing.T) {
		srv := newChatServer(t, chatFixed("should-not-run"))
		dir := writeProviderConfig(t, srv.URL+"/v1")
		args := append(runArgs(dir, "hello", "--json"), "--not-a-real-flag")
		stdout, stderr, code := runCLI(t, "", 15*time.Second, args...)
		requireExit2(t, stdout, stderr, code)
	})

	t.Run("missing prompt", func(t *testing.T) {
		srv := newChatServer(t, chatEcho())
		dir := writeProviderConfig(t, srv.URL+"/v1")
		args := []string{
			"run", "--agent", testProviderID, "--model", testModelID,
			"--config-dir", dir, "--workdir", t.TempDir(),
			"--timeout", "20s", "--json",
		}
		stdout, stderr, code := runCLI(t, "", 15*time.Second, args...)
		requireExit2(t, stdout, stderr, code)
	})

	t.Run("unknown agent", func(t *testing.T) {
		srv := newChatServer(t, chatFixed("should-not-run"))
		dir := writeProviderConfig(t, srv.URL+"/v1")
		args := runArgs(dir, "hello", "--json")
		for i, arg := range args {
			if arg == testProviderID {
				args[i] = "no-such-agent"
			}
		}
		stdout, stderr, code := runCLI(t, "", 15*time.Second, args...)
		requireExit2(t, stdout, stderr, code)
	})

	t.Run("unknown model", func(t *testing.T) {
		srv := newChatServer(t, chatFixed("should-not-run"))
		dir := writeProviderConfig(t, srv.URL+"/v1")
		args := runArgs(dir, "hello", "--json")
		for i, arg := range args {
			if arg == testModelID {
				args[i] = "not-a-configured-model"
			}
		}
		stdout, stderr, code := runCLI(t, "", 15*time.Second, args...)
		requireExit2(t, stdout, stderr, code)
	})

	t.Run("agent failure", func(t *testing.T) {
		srv := newChatServer(t, chatUnauthorized())
		dir := writeProviderConfig(t, srv.URL+"/v1")
		stdout, stderr, code := runCLI(t, "", runDeadline, runArgs(dir, "hello", "--json")...)
		if code != 1 {
			t.Fatalf("exit = %d, want 1\nstdout=%s\nstderr=%s", code, stdout, stderr)
		}
		doc := decodeOneObject(t, stdout)
		if got := jsonStringField(t, doc, "schema_version"); got != "1" {
			t.Fatalf("schema_version = %#v, want \"1\"", doc["schema_version"])
		}
		if got := jsonStringField(t, doc, "status"); got != "failed" {
			t.Fatalf("status = %q, want failed", got)
		}
		if got := jsonStringField(t, doc, "agent"); got != testProviderID {
			t.Fatalf("agent = %q, want %q", got, testProviderID)
		}
		if got := jsonStringField(t, doc, "model"); got != testModelID {
			t.Fatalf("model = %q, want %q", got, testModelID)
		}
		errText := jsonStringField(t, doc, "error")
		if !strings.Contains(errText, "cli-test unauthorized") {
			t.Fatalf("error = %q, want the agent failure", errText)
		}
		assertJSONNotOnStderr(t, stdout, stderr)
		if srv.hits.Load() == 0 {
			t.Fatal("exit 1 without calling the agent")
		}
	})

	t.Run("timeout", func(t *testing.T) {
		srv := newChatServer(t, chatHang())
		dir := writeProviderConfig(t, srv.URL+"/v1")
		args := runArgs(dir, "hello", "--json")
		for i, arg := range args {
			if arg == "20s" {
				args[i] = "3s"
			}
		}
		stdout, stderr, code := runCLI(t, "", 20*time.Second, args...)
		if code != 124 {
			t.Fatalf("exit = %d, want 124\nstdout=%s\nstderr=%s", code, stdout, stderr)
		}
		doc := decodeOneObject(t, stdout)
		assertRunSummary(t, doc, testProviderID, testModelID, "timeout", "")
		assertJSONNotOnStderr(t, stdout, stderr)
		if srv.hits.Load() == 0 {
			t.Fatal("exit 124 before the run reached the agent")
		}
	})
}

func TestPromptSources(t *testing.T) {
	t.Run("flag", func(t *testing.T) {
		const prompt = "prompt-flag-7c2e"
		assertPromptUsed(t, prompt, "", []string{"--prompt", prompt})
	})
	t.Run("file", func(t *testing.T) {
		const prompt = "prompt-file-7c2e"
		path := filepath.Join(t.TempDir(), "prompt.txt")
		if err := os.WriteFile(path, []byte(prompt), 0o600); err != nil {
			t.Fatalf("write prompt file: %v", err)
		}
		assertPromptUsed(t, prompt, "", []string{"--prompt-file", path})
	})
	t.Run("stdin", func(t *testing.T) {
		const prompt = "prompt-stdin-7c2e"
		assertPromptUsed(t, prompt, prompt, nil)
	})
	t.Run("flag and file", func(t *testing.T) {
		srv := newChatServer(t, chatEcho())
		dir := writeProviderConfig(t, srv.URL+"/v1")
		path := filepath.Join(t.TempDir(), "prompt.txt")
		if err := os.WriteFile(path, []byte("from-file"), 0o600); err != nil {
			t.Fatalf("write prompt file: %v", err)
		}
		args := runArgs(dir, "", "--json")
		args = append(args, "--prompt", "from-flag", "--prompt-file", path)
		stdout, stderr, code := runCLI(t, "", 15*time.Second, args...)
		requireExit2(t, stdout, stderr, code)
	})
}

func TestDependencyIsolation(t *testing.T) {
	root := repoRoot(t)
	filesCmd := exec.Command("go", "list", "-f", "{{.GoFiles}}", "./cmd/roam-runner")
	filesCmd.Dir = root
	filesOut, err := filesCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list ./cmd/roam-runner: CLI package is missing: %v\n%s", err, filesOut)
	}
	if strings.TrimSpace(string(filesOut)) == "[]" || strings.TrimSpace(string(filesOut)) == "" {
		t.Fatal("go list ./cmd/roam-runner: CLI package is missing: no non-test Go files")
	}
	cmd := exec.Command("go", "list", "-deps", "./cmd/roam-runner")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps ./cmd/roam-runner: %v\n%s", err, out)
	}
	forbidden := []string{
		"tailscale.com",
		"modernc.org/sqlite",
		"github.com/AliSaleemHasan/roam/internal/server",
		"github.com/AliSaleemHasan/roam/internal/transport",
		"github.com/AliSaleemHasan/roam/internal/webui",
	}
	for _, line := range strings.Fields(string(out)) {
		for _, bad := range forbidden {
			if line == bad || strings.HasPrefix(line, bad+"/") {
				t.Errorf("go list -deps includes %s", line)
			}
		}
	}
}

func assertPromptUsed(t *testing.T, prompt, stdin string, promptArgs []string) {
	t.Helper()
	srv := newChatServer(t, chatEcho())
	dir := writeProviderConfig(t, srv.URL+"/v1")
	args := baseRunArgs(dir)
	args = append(args, promptArgs...)
	args = append(args, "--json")
	stdout, stderr, code := runCLI(t, stdin, runDeadline, args...)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	doc := decodeOneObject(t, stdout)
	assertRunSummary(t, doc, testProviderID, testModelID, "completed", modelPrefix+prompt)
	assertJSONNotOnStderr(t, stdout, stderr)
	if srv.hits.Load() == 0 {
		t.Fatal("completed run did not call the agent")
	}
}

func requireExit2(t *testing.T, stdout, stderr string, code int) {
	t.Helper()
	if code != 2 {
		t.Fatalf("exit = %d, want 2\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if strings.TrimSpace(stdout) != "" {
		doc := decodeOneObject(t, stdout)
		if doc["status"] == "completed" {
			t.Fatalf("exit 2 wrote a completed result\n%s", stdout)
		}
	}
	if strings.Contains(stderr, `"schema_version"`) {
		t.Fatalf("JSON on stderr for exit 2: %s", stderr)
	}
}

func assertRunSummary(t *testing.T, doc map[string]any, agentID, modelID, status, output string) {
	t.Helper()
	if got := jsonStringField(t, doc, "schema_version"); got != "1" {
		t.Fatalf("schema_version = %#v, want \"1\"", doc["schema_version"])
	}
	if got := jsonStringField(t, doc, "status"); got != status {
		t.Fatalf("status = %q, want %q", got, status)
	}
	if got := jsonStringField(t, doc, "agent"); got != agentID {
		t.Fatalf("agent = %q, want %q", got, agentID)
	}
	if got := jsonStringField(t, doc, "model"); got != modelID {
		t.Fatalf("model = %q, want %q", got, modelID)
	}
	if got := jsonStringField(t, doc, "output"); got != output {
		t.Fatalf("output = %q, want %q", got, output)
	}
}

func resultSummary(line map[string]any) map[string]any {
	if _, ok := line["schema_version"]; ok {
		return line
	}
	for _, key := range []string{"result", "response", "run"} {
		nested, ok := line[key].(map[string]any)
		if ok {
			if _, has := nested["schema_version"]; has {
				return nested
			}
		}
	}
	return line
}

func assertJSONNotOnStderr(t *testing.T, stdout, stderr string) {
	t.Helper()
	if strings.Contains(stderr, `"schema_version"`) {
		t.Fatalf("stderr contains JSON schema_version\nstderr=%s", stderr)
	}
	trimmed := strings.TrimSpace(stdout)
	if trimmed != "" && strings.Contains(stderr, trimmed) {
		t.Fatalf("stdout JSON leaked onto stderr\nstderr=%s", stderr)
	}
}

func decodeOneObject(t *testing.T, stdout string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, stdout)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("stdout has trailing data after JSON object: %v\n%s", err, stdout)
	}
	if doc == nil {
		t.Fatalf("stdout JSON is not an object: %s", stdout)
	}
	return doc
}

func decodeObjectLine(t *testing.T, line string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(line), &doc); err != nil || doc == nil {
		t.Fatalf("stdout line is not a JSON object: %v\n%s", err, line)
	}
	return doc
}

func ndjsonLines(t *testing.T, stdout string) []string {
	t.Helper()
	if strings.TrimSpace(stdout) == "" {
		t.Fatal("stdout is empty, want NDJSON")
	}
	raw := strings.Split(stdout, "\n")
	lines := make([]string, 0, len(raw))
	for i, line := range raw {
		if strings.TrimSpace(line) == "" {
			if i == len(raw)-1 {
				continue
			}
			t.Fatalf("blank line mixed into NDJSON stdout: %q", stdout)
		}
		lines = append(lines, line)
	}
	return lines
}

func jsonStringField(t *testing.T, doc map[string]any, key string) string {
	t.Helper()
	v, ok := doc[key]
	if !ok {
		t.Fatalf("missing %q in %#v", key, doc)
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("%s = %#v, want a JSON string", key, v)
	}
	return s
}

func requireJSONArray(t *testing.T, doc map[string]any, key string) {
	t.Helper()
	v, ok := doc[key]
	if !ok {
		t.Fatalf("missing %q in %#v", key, doc)
	}
	if _, ok := v.([]any); !ok {
		t.Fatalf("%s = %#v, want a JSON array", key, v)
	}
}

func runArgs(configDir, prompt string, modeFlag string) []string {
	args := baseRunArgs(configDir)
	if prompt != "" {
		args = append(args, "--prompt", prompt)
	}
	args = append(args, modeFlag)
	return args
}

func baseRunArgs(configDir string) []string {
	return []string{
		"run",
		"--agent", testProviderID,
		"--model", testModelID,
		"--config-dir", configDir,
		"--workdir", configDir,
		"--timeout", "20s",
	}
}

func writeProviderConfig(t *testing.T, baseURL string) string {
	t.Helper()
	dir := t.TempDir()
	body := fmt.Sprintf("providers:\n  - id: %s\n    base_url: %s\n    models:\n      - %s\n", testProviderID, baseURL, testModelID)
	if err := os.WriteFile(filepath.Join(dir, "providers.yaml"), []byte(body), 0o600); err != nil {
		t.Fatalf("write providers.yaml: %v", err)
	}
	return dir
}

type chatMode int

const (
	modeFixed chatMode = iota
	modeEcho
	modeUnauthorized
	modeHang
)

type chatBehavior struct {
	mode chatMode
	text string
}

func chatFixed(text string) chatBehavior { return chatBehavior{mode: modeFixed, text: text} }
func chatEcho() chatBehavior             { return chatBehavior{mode: modeEcho} }
func chatUnauthorized() chatBehavior     { return chatBehavior{mode: modeUnauthorized} }
func chatHang() chatBehavior             { return chatBehavior{mode: modeHang} }

type chatServer struct {
	*httptest.Server
	hits atomic.Int32
}

func newChatServer(t *testing.T, behavior chatBehavior) *chatServer {
	t.Helper()
	cs := &chatServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		cs.hits.Add(1)
		switch behavior.mode {
		case modeHang:
			<-r.Context().Done()
		case modeUnauthorized:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"cli-test unauthorized","type":"auth"}}`)
		default:
			text := behavior.text
			if behavior.mode == modeEcho {
				text = modelPrefix + userPrompt(body)
			}
			writeSSE(w, text)
		}
	}))
	t.Cleanup(cs.Close)
	return cs
}

func userPrompt(body []byte) string {
	var req struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return ""
	}
	var b strings.Builder
	for _, msg := range req.Messages {
		if msg.Role != "user" {
			continue
		}
		var text string
		if err := json.Unmarshal(msg.Content, &text); err == nil {
			b.WriteString(text)
			continue
		}
		var parts []struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(msg.Content, &parts); err == nil {
			for _, part := range parts {
				b.WriteString(part.Text)
			}
		}
	}
	return b.String()
}

func writeSSE(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	parts := []string{text}
	if len(text) > 1 {
		mid := len(text) / 2
		parts = []string{text[:mid], text[mid:]}
	}
	for i, part := range parts {
		frame := map[string]any{
			"choices": []any{
				map[string]any{
					"index": 0,
					"delta": map[string]any{"content": part},
				},
			},
		}
		choice := frame["choices"].([]any)[0].(map[string]any)
		if i == len(parts)-1 {
			choice["finish_reason"] = "stop"
		}
		raw, _ := json.Marshal(frame)
		fmt.Fprintf(w, "data: %s\n\n", raw)
		if flusher != nil {
			flusher.Flush()
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func roamRunnerBin(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "roam-runner-cli-*")
		if err != nil {
			buildErr = err
			return
		}
		bin := filepath.Join(dir, "roam-runner")
		cmd := exec.Command("go", "build", "-o", bin, "./cmd/roam-runner")
		cmd.Dir = moduleRoot()
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build ./cmd/roam-runner: CLI program is missing: %w\n%s", err, out)
			return
		}
		builtBin = bin
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

func runCLI(t *testing.T, stdin string, deadline time.Duration, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, roamRunnerBin(t), args...)
	cmd.Dir = t.TempDir()
	cmd.Env = isolatedEnv(t)
	cmd.Stdin = strings.NewReader(stdin)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	stdout, stderr := outBuf.String(), errBuf.String()
	if ctx.Err() != nil && cmd.ProcessState == nil {
		t.Fatalf("roam-runner did not exit within %s: %v\nstdout=%s\nstderr=%s", deadline, ctx.Err(), stdout, stderr)
	}
	if ctx.Err() != nil && !cmd.ProcessState.Exited() {
		t.Fatalf("roam-runner did not exit within %s: %v\nstdout=%s\nstderr=%s", deadline, ctx.Err(), stdout, stderr)
	}
	if err == nil {
		return stdout, stderr, 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout, stderr, exitErr.ExitCode()
	}
	t.Fatalf("exec roam-runner: %v\nstdout=%s\nstderr=%s", err, stdout, stderr)
	return stdout, stderr, -1
}

func isolatedEnv(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	path := t.TempDir()
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch key {
		case "HOME", "PATH", "XDG_CONFIG_HOME":
			continue
		default:
			env = append(env, kv)
		}
	}
	return append(env, "HOME="+home, "PATH="+path, "XDG_CONFIG_HOME="+home)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root := moduleRoot()
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repo root %s: %v", root, err)
	}
	return root
}

func moduleRoot() string {
	// Tests run with the package directory as the working directory.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return filepath.Join("..", "..")
	}
	return root
}
