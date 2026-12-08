package agent_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

const (
	acpResumeHelperEnv = "GO_WANT_ACP_RESUME_CAPABILITY_HELPER"
	acpResumeModeEnv   = "ACP_RESUME_CAPABILITY_MODE"
	acpResumeLogEnv    = "ACP_RESUME_CAPABILITY_LOG"

	acpResumeReplayText = "replayed-load-update-not-a-new-roam-event"
	acpResumeNativeID   = "native-load-replay"
)

func TestACPResumeCapabilityHelper(t *testing.T) {
	if os.Getenv(acpResumeHelperEnv) != "1" {
		return
	}

	logPath := os.Getenv(acpResumeLogEnv)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(2)
	}
	defer logFile.Close()

	mode := os.Getenv(acpResumeModeEnv)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)

	writeJSON := func(v any) error {
		payload, err := json.Marshal(v)
		if err != nil {
			return err
		}
		payload = append(payload, '\n')
		_, err = os.Stdout.Write(payload)
		return err
	}
	writeResult := func(id json.RawMessage, result any) error {
		return writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"result":  result,
		})
	}
	writeError := func(id json.RawMessage, message string) error {
		return writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"error": map[string]any{
				"code":    -32603,
				"message": message,
			},
		})
	}
	emitReplay := func(sessionID string) error {
		if err := writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"method":  "session/update",
			"params": map[string]any{
				"sessionId": sessionID,
				"update": map[string]any{
					"sessionUpdate": "agent_message_chunk",
					"content": map[string]any{
						"type": "text",
						"text": acpResumeReplayText,
					},
				},
			},
		}); err != nil {
			return err
		}
		_, err := logFile.WriteString(`{"emitted":"` + acpResumeReplayText + `"}` + "\n")
		if err != nil {
			return err
		}
		return logFile.Sync()
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if _, err := logFile.WriteString(line + "\n"); err != nil {
			os.Exit(2)
		}
		if err := logFile.Sync(); err != nil {
			os.Exit(2)
		}

		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			os.Exit(3)
		}

		var rpcErr error
		switch req.Method {
		case "initialize":
			if mode == "init-fail" {
				rpcErr = writeError(req.ID, "initialize failed")
				break
			}
			caps := map[string]any{"loadSession": false}
			switch mode {
			case "resume", "resume-gone":
				caps["loadSession"] = mode == "resume"
				caps["sessionCapabilities"] = map[string]any{"resume": map[string]any{}}
			case "load", "load-gone", "start":
				caps["loadSession"] = true
			}
			rpcErr = writeResult(req.ID, map[string]any{
				"protocolVersion":   1,
				"agentCapabilities": caps,
			})
		case "session/new":
			rpcErr = writeResult(req.ID, map[string]any{"sessionId": acpResumeNativeID})
		case "session/resume":
			if mode == "resume-gone" {
				rpcErr = writeError(req.ID, "native session is gone")
				break
			}
			rpcErr = writeResult(req.ID, map[string]any{})
		case "session/load":
			var params struct {
				SessionID string `json:"sessionId"`
			}
			_ = json.Unmarshal(req.Params, &params)
			if mode == "load" {
				if err := emitReplay(params.SessionID); err != nil {
					os.Exit(4)
				}
			}
			if mode == "load-gone" {
				rpcErr = writeError(req.ID, "native session is gone")
				break
			}
			rpcErr = writeResult(req.ID, map[string]any{})
		case "session/set_model", "session/prompt":
			rpcErr = writeResult(req.ID, map[string]any{})
		default:
			if len(req.ID) > 0 {
				rpcErr = writeResult(req.ID, map[string]any{})
			}
		}
		if rpcErr != nil {
			os.Exit(4)
		}
	}
	os.Exit(0)
}

func newResumeCapabilityAdapter(t *testing.T, mode, logPath string) *agent.ACPAdapter {
	t.Helper()
	t.Setenv(acpResumeHelperEnv, "1")
	t.Setenv(acpResumeModeEnv, mode)
	t.Setenv(acpResumeLogEnv, logPath)
	return agent.NewACPAdapter(agent.ACPConfig{
		Agent: config.AgentSpec{
			ID:       "fake-acp-resume",
			Protocol: config.ProtocolACP,
			Command:  os.Args[0],
			Args:     []string{"-test.run=^TestACPResumeCapabilityHelper$"},
			EnvAllowlist: []string{
				acpResumeHelperEnv,
				acpResumeModeEnv,
				acpResumeLogEnv,
			},
		},
	})
}

type acpResumeRPC struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func readACPResumeLog(t *testing.T, logPath string) []acpResumeRPC {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read ACP rpc log %q: %v", logPath, err)
	}
	var reqs []acpResumeRPC
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, `"emitted"`) {
			continue
		}
		var req acpResumeRPC
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			t.Fatalf("unmarshal ACP rpc line %q: %v", line, err)
		}
		reqs = append(reqs, req)
	}
	return reqs
}

func acpResumeMethods(reqs []acpResumeRPC) []string {
	methods := make([]string, 0, len(reqs))
	for _, req := range reqs {
		if req.Method != "" {
			methods = append(methods, req.Method)
		}
	}
	return methods
}

func countMethod(methods []string, method string) int {
	n := 0
	for _, got := range methods {
		if got == method {
			n++
		}
	}
	return n
}

func methodsAfter(methods []string, method string) []string {
	for i, got := range methods {
		if got == method {
			return methods[i+1:]
		}
	}
	return nil
}

func TestACPResumeUsesSessionResumeWhenInitializeAdvertisesIt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logPath := filepath.Join(t.TempDir(), "rpc.log")
	adapter := newResumeCapabilityAdapter(t, "resume", logPath)
	const nativeID = "native-advertised-resume"
	handle, err := adapter.Resume(ctx, agent.ResumeRequest{
		SessionID:       "sess-resume-cap",
		NativeSessionID: nativeID,
		WorkDir:         t.TempDir(),
		ModelID:         "m1",
	})
	methods := acpResumeMethods(readACPResumeLog(t, logPath))
	if err != nil {
		t.Fatalf("Resume: %v; methods %v", err, methods)
	}
	t.Cleanup(func() { _ = adapter.Stop(context.Background(), handle.SessionID) })
	if countMethod(methods, "session/resume") != 1 || countMethod(methods, "session/load") != 0 || countMethod(methods, "session/new") != 0 {
		t.Fatalf("methods = %v, want one session/resume and no session/load or session/new", methods)
	}
	if handle.NativeSessionID != nativeID {
		t.Fatalf("native id = %q, want %q", handle.NativeSessionID, nativeID)
	}
	for _, req := range readACPResumeLog(t, logPath) {
		if req.Method != "session/resume" {
			continue
		}
		var params struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			t.Fatalf("session/resume params: %v", err)
		}
		if params.SessionID != nativeID {
			t.Fatalf("session/resume sessionId = %q, want %q", params.SessionID, nativeID)
		}
	}
}

func TestACPResumeReturnsCapabilityUnsupportedWhenInitializeAdvertisesNeither(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logPath := filepath.Join(t.TempDir(), "rpc.log")
	adapter := newResumeCapabilityAdapter(t, "neither", logPath)
	_, err := adapter.Resume(ctx, agent.ResumeRequest{
		SessionID:       "sess-neither",
		NativeSessionID: "native-neither",
		WorkDir:         t.TempDir(),
	})
	methods := acpResumeMethods(readACPResumeLog(t, logPath))
	var agentErr *agent.AgentError
	if !errors.As(err, &agentErr) || agentErr.Kind != agent.ErrorKind("CAPABILITY_UNSUPPORTED") {
		got := ""
		if agentErr != nil {
			got = string(agentErr.Kind)
		}
		t.Fatalf("Kind = %q, want %q; err = %v; methods %v", got, agent.ErrorKind("CAPABILITY_UNSUPPORTED"), err, methods)
	}
	if countMethod(methods, "session/new") != 0 {
		t.Fatalf("session/new was called: %v", methods)
	}
}

func TestACPResumeReturnsSessionGoneWhenLoadOrResumeRPCFails(t *testing.T) {
	for _, mode := range []string{"load-gone", "resume-gone"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			logPath := filepath.Join(t.TempDir(), "rpc.log")
			adapter := newResumeCapabilityAdapter(t, mode, logPath)
			_, err := adapter.Resume(ctx, agent.ResumeRequest{
				SessionID:       "sess-gone",
				NativeSessionID: "native-gone",
				WorkDir:         t.TempDir(),
			})
			methods := acpResumeMethods(readACPResumeLog(t, logPath))
			var agentErr *agent.AgentError
			if !errors.As(err, &agentErr) || agentErr.Kind != agent.ErrorKind("SESSION_GONE") {
				got := ""
				if agentErr != nil {
					got = string(agentErr.Kind)
				}
				t.Fatalf("Kind = %q, want %q; err = %v; methods %v", got, agent.ErrorKind("SESSION_GONE"), err, methods)
			}
			after := methodsAfter(methods, "initialize")
			switch mode {
			case "resume-gone":
				if countMethod(methods, "session/resume") != 1 || countMethod(after, "session/resume") != 1 || countMethod(methods, "session/load") != 0 || countMethod(methods, "session/new") != 0 {
					t.Fatalf("methods = %v, want one session/resume after initialize and no session/load or session/new", methods)
				}
			case "load-gone":
				if countMethod(methods, "session/load") != 1 || countMethod(after, "session/load") != 1 || countMethod(methods, "session/resume") != 0 || countMethod(methods, "session/new") != 0 {
					t.Fatalf("methods = %v, want one session/load after initialize and no session/resume or session/new", methods)
				}
			default:
				t.Fatalf("unknown mode %q", mode)
			}
		})
	}
}

func TestACPResumeReturnsSpawnOrInitializeFailureWithoutASecondProcess(t *testing.T) {
	t.Run("missing binary", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		adapter := agent.NewACPAdapter(agent.ACPConfig{
			Agent: config.AgentSpec{
				ID:       "missing-acp",
				Protocol: config.ProtocolACP,
				Command:  filepath.Join(t.TempDir(), "missing-acp-binary"),
			},
		})
		_, err := adapter.Resume(ctx, agent.ResumeRequest{
			SessionID:       "sess-spawn",
			NativeSessionID: "native-spawn",
			WorkDir:         t.TempDir(),
		})
		assertNotCapabilityOrGone(t, err)
		var agentErr *agent.AgentError
		if !errors.As(err, &agentErr) || !strings.Contains(agentErr.Message, "failed to start ACP subprocess") {
			t.Fatalf("Resume err = %v, want the spawn error", err)
		}
	})

	t.Run("initialize error", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		logPath := filepath.Join(t.TempDir(), "rpc.log")
		adapter := newResumeCapabilityAdapter(t, "init-fail", logPath)
		_, err := adapter.Resume(ctx, agent.ResumeRequest{
			SessionID:       "sess-init",
			NativeSessionID: "native-init",
			WorkDir:         t.TempDir(),
		})
		methods := acpResumeMethods(readACPResumeLog(t, logPath))
		assertNotCapabilityOrGone(t, err)
		if !strings.Contains(err.Error(), "initialize failed") {
			t.Fatalf("Resume err = %v, want the initialize error returned", err)
		}
		if countMethod(methods, "initialize") != 1 || countMethod(methods, "session/new") != 0 {
			t.Fatalf("methods = %v, want one initialize and no session/new", methods)
		}
	})

	t.Run("process exits before initialize", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		countPath := filepath.Join(t.TempDir(), "spawns")
		scriptPath := filepath.Join(t.TempDir(), "exit-agent")
		script := "#!/bin/sh\nprintf 'x\\n' >> \"$ACP_RESUME_SPAWN_COUNT\"\nexit 1\n"
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatalf("write agent script: %v", err)
		}
		t.Setenv("ACP_RESUME_SPAWN_COUNT", countPath)
		adapter := agent.NewACPAdapter(agent.ACPConfig{
			Agent: config.AgentSpec{
				ID:           "exit-acp",
				Protocol:     config.ProtocolACP,
				Command:      scriptPath,
				EnvAllowlist: []string{"ACP_RESUME_SPAWN_COUNT"},
			},
		})
		_, err := adapter.Resume(ctx, agent.ResumeRequest{
			SessionID:       "sess-exit",
			NativeSessionID: "native-exit",
			WorkDir:         t.TempDir(),
		})
		assertNotCapabilityOrGone(t, err)
		spawns, readErr := os.ReadFile(countPath)
		if readErr != nil {
			t.Fatalf("read spawn count: %v (resume err %v)", readErr, err)
		}
		if n := strings.Count(string(spawns), "x"); n != 1 {
			t.Fatalf("agent processes = %d, want 1; resume err %v", n, err)
		}
	})
}

func assertNotCapabilityOrGone(t *testing.T, err error) {
	t.Helper()
	var agentErr *agent.AgentError
	if !errors.As(err, &agentErr) {
		t.Fatalf("Resume err = %v, want *agent.AgentError", err)
	}
	if agentErr.Kind == agent.ErrorKind("CAPABILITY_UNSUPPORTED") || agentErr.Kind == agent.ErrorKind("SESSION_GONE") {
		t.Fatalf("Kind = %q, want the spawn or initialize error", agentErr.Kind)
	}
}

func TestLoadSessionReplayIsNotStoredAsNewRoamEvents(t *testing.T) {
	t.Run("live paused session", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		st := openACPResumeFileStore(t)
		project := t.TempDir()
		if err := st.CreateProject(ctx, store.Project{ID: "proj-replay", Name: "replay", Path: project, VCSType: "git"}); err != nil {
			t.Fatalf("create project: %v", err)
		}
		startLog := filepath.Join(t.TempDir(), "start.log")
		adapter := newResumeCapabilityAdapter(t, "start", startLog)
		eng := newACPResumeEngine(t, st, adapter)
		useWorktree := false
		sess, err := eng.Create(ctx, session.CreateRequest{
			SessionID:     "sess-load-replay",
			ProjectID:     "proj-replay",
			AgentID:       "agy",
			ModelID:       "m1",
			InitialPrompt: "find the bug",
			UseWorktree:   &useWorktree,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if sess.NativeSessionID != acpResumeNativeID {
			t.Fatalf("native id after Create = %q, want %q", sess.NativeSessionID, acpResumeNativeID)
		}
		if err := eng.Stop(ctx, sess.ID); err != nil {
			t.Fatalf("Stop: %v", err)
		}

		loadLog := filepath.Join(t.TempDir(), "load.log")
		t.Setenv(acpResumeModeEnv, "load")
		t.Setenv(acpResumeLogEnv, loadLog)
		resumed, err := eng.Resume(ctx, sess.ID, "")
		if err != nil {
			t.Fatalf("Resume: %v", err)
		}
		if resumed.ID != sess.ID {
			t.Fatalf("resumed id = %q, want %q", resumed.ID, sess.ID)
		}
		if resumed.Status != string(agent.StateRunning) {
			t.Fatalf("status = %q, want %q", resumed.Status, agent.StateRunning)
		}
		if resumed.NativeSessionID != acpResumeNativeID {
			t.Fatalf("native id = %q, want %q", resumed.NativeSessionID, acpResumeNativeID)
		}
		methods := acpResumeMethods(readACPResumeLog(t, loadLog))
		if countMethod(methods, "session/load") != 1 || countMethod(methods, "session/resume") != 0 || countMethod(methods, "session/new") != 0 {
			t.Fatalf("methods = %v, want session/load and not session/resume or session/new", methods)
		}
		logText, err := os.ReadFile(loadLog)
		if err != nil {
			t.Fatalf("read load log: %v", err)
		}
		if !strings.Contains(string(logText), acpResumeReplayText) {
			t.Fatalf("helper did not emit the load replay; log = %s", logText)
		}
		closeErr := eng.Close(ctx)
		assertReplayAbsent(t, st, sess.ID)
		if closeErr != nil {
			t.Fatalf("Close: %v", closeErr)
		}
	})
}

func openACPResumeFileStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "roam.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("store.Open(%s): %v", path, err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func newACPResumeEngine(t *testing.T, st *store.SQLiteStore, adapter *agent.ACPAdapter) *session.SessionEngine {
	t.Helper()
	eng := session.NewSessionEngine(session.EngineConfig{
		Store:         st,
		Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
		Leases:        vcs.NewWriterLease(),
		Providers:     map[string]agent.AgentProvider{"agy": adapter},
		FlushInterval: 20 * time.Millisecond,
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	return eng
}

func assertReplayAbsent(t *testing.T, st *store.SQLiteStore, sessionID string) {
	t.Helper()
	events, err := st.ListEventsAfter(context.Background(), sessionID, 0, 200)
	if err != nil {
		t.Fatalf("ListEventsAfter: %v", err)
	}
	for _, ev := range events {
		if strings.Contains(ev.PayloadJSON, acpResumeReplayText) {
			t.Fatalf("stored events include replayed session/update %q", acpResumeReplayText)
		}
	}
}
