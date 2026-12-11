package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const stubACPModel = "stub-acp-model"

// discover probes well-known ACP binaries on PATH. The stub is installed as codex.
const stubACPBinary = "codex"

func TestE2EDiscoverJSON(t *testing.T) {
	srv := newChatServer(t, chatFixed("discover-should-not-run"))
	dir := writeProviderConfig(t, srv.URL+"/v1")
	stubDir, stubBin := writeStubACP(t)

	stdout, stderr, code := runBinary(t, "", stubDir, 20*time.Second,
		"discover", "--json", "--config-dir", dir, "--timeout", "8s")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	doc := decodeOneObject(t, stdout)
	if got := jsonStringField(t, doc, "schema_version"); got != "1" {
		t.Fatalf("schema_version = %#v, want \"1\"", doc["schema_version"])
	}
	requireJSONArray(t, doc, "agents")
	requireJSONArray(t, doc, "providers")
	assertNoLogLines(t, stdout)
	assertNoJSONDocument(t, stderr)

	agent := objectByID(t, doc, "agents", stubACPBinary)
	if got := jsonStringField(t, agent, "protocol"); got != "acp" {
		t.Fatalf("protocol = %q, want acp", got)
	}
	if got := jsonStringField(t, agent, "command"); got != stubBin {
		t.Fatalf("command = %q, want stub %q", got, stubBin)
	}
	assertListContains(t, agent, "models", stubACPModel)

	provider := objectByID(t, doc, "providers", testProviderID)
	if got := jsonStringField(t, provider, "base_url"); got != srv.URL+"/v1" {
		t.Fatalf("base_url = %q, want %q", got, srv.URL+"/v1")
	}
	assertListContains(t, provider, "models", testModelID)
}

func TestE2ERunJSONAndStream(t *testing.T) {
	const prompt = "prompt-for-e2e-run"
	const want = "runner-e2e-output-7c2e"
	srv := newChatServer(t, chatFixed(want))
	dir := writeProviderConfig(t, srv.URL+"/v1")

	stdout, stderr, code := runCLI(t, "", runDeadline, runArgs(dir, prompt, "--json")...)
	if code != 0 {
		t.Fatalf("run --json exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	doc := decodeOneObject(t, stdout)
	assertRunSummary(t, doc, testProviderID, testModelID, "completed", want)
	assertNoLogLines(t, stdout)
	assertJSONNotOnStderr(t, stdout, stderr)
	if srv.hits.Load() == 0 {
		t.Fatal("run --json exited 0 without calling the agent")
	}

	before := srv.hits.Load()
	stdout, stderr, code = runCLI(t, "", runDeadline, runArgs(dir, prompt, "--stream")...)
	if code != 0 {
		t.Fatalf("run --stream exit = %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	assertNoLogLines(t, stdout)
	lines := ndjsonLines(t, stdout)
	if len(lines) < 2 {
		t.Fatalf("stdout lines = %d, want NDJSON events plus event.result\n%s", len(lines), stdout)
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
	if srv.hits.Load() == before {
		t.Fatal("run --stream exited 0 without calling the agent")
	}
}

func TestE2EPromptFileAndStdin(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		const prompt = "prompt-file-e2e-7c2e"
		path := filepath.Join(t.TempDir(), "prompt.txt")
		if err := os.WriteFile(path, []byte(prompt), 0o600); err != nil {
			t.Fatalf("write prompt file: %v", err)
		}
		assertPromptDelivered(t, prompt, "", "--prompt-file", path)
	})
	t.Run("stdin", func(t *testing.T) {
		const prompt = "prompt-stdin-e2e-7c2e"
		assertPromptDelivered(t, prompt, prompt)
	})
}

func TestE2EUnknownAgent(t *testing.T) {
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
	assertNoJSONDocument(t, stderr)
	if srv.hits.Load() != 0 {
		t.Fatal("unknown agent called the OpenAI server")
	}
}

func TestE2ETimeout(t *testing.T) {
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
	assertNoLogLines(t, stdout)
	assertNoJSONDocument(t, stderr)
	if srv.hits.Load() == 0 {
		t.Fatal("exit 124 before the run reached the agent")
	}
}

func TestE2EBatchApplyGuide(t *testing.T) {
	path := filepath.Join(repoRoot(t), "docs", "roam-runner.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("docs/roam-runner.md: %v", err)
	}
	text := string(body)
	if !schemaVersionOne.MatchString(text) {
		t.Fatal(`docs/roam-runner.md must state schema_version "1"`)
	}
	for _, code := range []string{"0", "1", "2", "124"} {
		if !statesExitCode(text, code) {
			t.Fatalf("docs/roam-runner.md must state exit code %s", code)
		}
	}
	if !strings.Contains(text, "subprocess.run") || !strings.Contains(text, "batch-apply") {
		t.Fatal("docs/roam-runner.md must include a Python subprocess.run example for batch-apply")
	}
}

func assertPromptDelivered(t *testing.T, prompt, stdin string, promptArgs ...string) {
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
	assertNoLogLines(t, stdout)
	assertJSONNotOnStderr(t, stdout, stderr)
	if srv.hits.Load() == 0 {
		t.Fatal("completed run did not call the agent")
	}
}

func objectByID(t *testing.T, doc map[string]any, field, id string) map[string]any {
	t.Helper()
	raw, ok := doc[field].([]any)
	if !ok {
		t.Fatalf("%s = %#v, want a JSON array", field, doc[field])
	}
	for _, item := range raw {
		obj, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("%s entry is not an object: %#v", field, item)
		}
		if jsonStringField(t, obj, "id") == id {
			return obj
		}
	}
	t.Fatalf("%s does not include %q", field, id)
	return nil
}

func assertListContains(t *testing.T, obj map[string]any, key, want string) {
	t.Helper()
	raw, ok := obj[key].([]any)
	if !ok {
		t.Fatalf("%s = %#v, want a JSON array containing %q", key, obj[key], want)
	}
	for _, item := range raw {
		if s, _ := item.(string); s == want {
			return
		}
	}
	t.Fatalf("%s = %#v, want %q", key, raw, want)
}

func assertNoLogLines(t *testing.T, stdout string) {
	t.Helper()
	if strings.TrimSpace(stdout) == "" {
		t.Fatal("stdout is empty, want JSON")
	}
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "{") {
			t.Fatalf("stdout has a log line: %s", line)
		}
	}
}

func assertNoJSONDocument(t *testing.T, stderr string) {
	t.Helper()
	if hasJSONDocument(stderr) {
		t.Fatalf("stderr has a JSON document:\n%s", stderr)
	}
}

func hasJSONDocument(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	for {
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			return false
		}
		if err != nil {
			break
		}
		switch v.(type) {
		case map[string]any, []any:
			return true
		}
	}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || (line[0] != '{' && line[0] != '[') {
			continue
		}
		var v any
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		switch v.(type) {
		case map[string]any, []any:
			return true
		}
	}
	return false
}

var schemaVersionOne = regexp.MustCompile(`schema_version["'\s:=]*["']1["']`)

func statesExitCode(text, code string) bool {
	if !regexp.MustCompile(`(?i)\bexit\b`).MatchString(text) {
		return false
	}
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(code) + `\b`).MatchString(text)
}

func writeStubACP(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, stubACPBinary)
	script := fmt.Sprintf(`#!/usr/bin/python3
import json
import sys

MODEL = %q

def reply(req_id, result):
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req_id, "result": result}) + "\n")
    sys.stdout.flush()

for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    method = req.get("method")
    req_id = req.get("id")
    if method == "initialize":
        reply(req_id, {
            "protocolVersion": 1,
            "agentCapabilities": {"loadSession": False},
        })
    elif method == "session/new":
        reply(req_id, {
            "sessionId": "e2e-stub",
            "models": {
                "currentModelId": MODEL,
                "availableModels": [{"modelId": MODEL, "name": "Stub ACP"}],
            },
        })
`, stubACPModel)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub ACP executable: %v", err)
	}
	return dir, bin
}

func runBinary(t *testing.T, stdin, pathDir string, deadline time.Duration, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, roamRunnerBin(t), args...)
	cmd.Dir = t.TempDir()
	env := isolatedEnv(t)
	if pathDir != "" {
		for i, kv := range env {
			if strings.HasPrefix(kv, "PATH=") {
				env[i] = "PATH=" + pathDir
				break
			}
		}
	}
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	stdout, stderr := outBuf.String(), errBuf.String()
	if ctx.Err() != nil && (cmd.ProcessState == nil || !cmd.ProcessState.Exited()) {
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
