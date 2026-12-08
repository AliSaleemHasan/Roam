package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	acpProtocolVersion            = 1
	maxConsecutiveMalformedFrames = 3
	maxFrameBytes                 = 4 << 20
	maxStderrBytes                = 16 << 10
	eventChannelBuffer            = 64
	stopGraceTimeout              = 2 * time.Second
)

// ACPConfig configures an ACPAdapter instance.
type ACPConfig struct {
	Agent      config.AgentSpec
	MCPServers []MCPServerConfig
}

// ACPAdapter implements AgentProvider over ACP JSON-RPC 2.0 stdio subprocesses.
type ACPAdapter struct {
	cfg      ACPConfig
	mu       sync.RWMutex
	sessions map[string]*acpSession
}

var _ AgentProvider = (*ACPAdapter)(nil)

// NewACPAdapter creates a new ACPAdapter for the given configuration.
func NewACPAdapter(cfg ACPConfig) *ACPAdapter {
	return &ACPAdapter{
		cfg:      cfg,
		sessions: make(map[string]*acpSession),
	}
}

func (a *ACPAdapter) StartSession(ctx context.Context, req StartRequest) (*SessionHandle, error) {
	if req.SessionID == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session_id is required"}
	}
	if a.sessionExists(req.SessionID) {
		return nil, &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("session %q already active", req.SessionID)}
	}

	sess, err := a.spawnSession(req.SessionID, req.WorkDir)
	if err != nil {
		return nil, err
	}

	if _, err := sess.initialize(ctx); err != nil {
		_ = sess.stop(ctx)
		return nil, err
	}

	var res sessionNewResult
	err = sess.callRPC(ctx, "session/new", sessionNewParams{
		Cwd:        req.WorkDir,
		MCPServers: mergeMCPServers(a.cfg.MCPServers, req.MCPServers),
	}, &res)
	if err != nil {
		_ = sess.stop(ctx)
		return nil, err
	}
	if res.SessionID == "" {
		_ = sess.stop(ctx)
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session/new returned empty sessionId"}
	}

	sess.setNativeSessionID(res.SessionID)
	if modelID := strings.TrimSpace(req.ModelID); modelID != "" {
		if err := sess.callRPC(ctx, "session/set_model", sessionSetModelParams{
			SessionID: res.SessionID,
			ModelID:   modelID,
		}, nil); err != nil {
			_ = sess.stop(ctx)
			return nil, err
		}
	}
	if err := a.registerSession(req.SessionID, sess); err != nil {
		_ = sess.stop(ctx)
		return nil, err
	}

	return &SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: res.SessionID,
		Events:          sess.events,
	}, nil
}

func (a *ACPAdapter) Resume(ctx context.Context, req ResumeRequest) (*SessionHandle, error) {
	if req.SessionID == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session_id is required"}
	}
	if req.NativeSessionID == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "native_session_id is required"}
	}
	if a.sessionExists(req.SessionID) {
		return nil, &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("session %q already active", req.SessionID)}
	}

	sess, err := a.spawnSession(req.SessionID, req.WorkDir)
	if err != nil {
		return nil, err
	}

	initRes, err := sess.initialize(ctx)
	if err != nil {
		_ = sess.stop(ctx)
		return nil, err
	}

	mcpServers := mergeMCPServers(a.cfg.MCPServers, req.MCPServers)
	switch {
	case initRes.sessionResumeAdvertised():
		err = sess.callRPC(ctx, "session/resume", sessionResumeParams{
			SessionID:  req.NativeSessionID,
			Cwd:        req.WorkDir,
			MCPServers: mcpServers,
		}, nil)
	case initRes.AgentCapabilities.LoadSession:
		sess.setSuppressUpdates(true)
		err = sess.callRPC(ctx, "session/load", sessionLoadParams{
			SessionID:  req.NativeSessionID,
			Cwd:        req.WorkDir,
			MCPServers: mcpServers,
		}, nil)
		sess.setSuppressUpdates(false)
	default:
		_ = sess.stop(ctx)
		return nil, &AgentError{Kind: ErrorCapabilityUnsupported, Message: "agent does not support session resume"}
	}
	if err != nil {
		_ = sess.stop(ctx)
		return nil, &AgentError{Kind: ErrorSessionGone, Message: "native session is gone", Err: err}
	}

	sess.setNativeSessionID(req.NativeSessionID)
	if err := a.registerSession(req.SessionID, sess); err != nil {
		_ = sess.stop(ctx)
		return nil, err
	}

	return &SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: req.NativeSessionID,
		Events:          sess.events,
	}, nil
}

func (a *ACPAdapter) SendInput(ctx context.Context, sessionID string, input Input) error {
	if err := textlessAudioUnsupported(input); err != nil {
		return err
	}
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}

	return sess.callRPC(ctx, "session/prompt", sessionPromptParams{
		SessionID: sess.getNativeSessionID(),
		Prompt: []promptContent{
			{Type: "text", Text: input.Text},
		},
	}, nil)
}

func (a *ACPAdapter) RespondPermission(ctx context.Context, sessionID string, reply PermissionReply) error {
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}
	return sess.respondPermission(ctx, reply)
}

func (a *ACPAdapter) Stop(ctx context.Context, sessionID string) error {
	a.mu.Lock()
	sess, ok := a.sessions[sessionID]
	delete(a.sessions, sessionID)
	a.mu.Unlock()
	if !ok {
		return nil
	}
	return sess.stop(ctx)
}

func (a *ACPAdapter) sessionExists(sessionID string) bool {
	a.mu.RLock()
	_, ok := a.sessions[sessionID]
	a.mu.RUnlock()
	return ok
}

func (a *ACPAdapter) getSession(sessionID string) (*acpSession, bool) {
	a.mu.RLock()
	sess, ok := a.sessions[sessionID]
	a.mu.RUnlock()
	return sess, ok
}

func (a *ACPAdapter) registerSession(sessionID string, sess *acpSession) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.sessions[sessionID]; exists {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("session %q already active", sessionID)}
	}
	a.sessions[sessionID] = sess
	return nil
}

func (a *ACPAdapter) spawnSession(sessionID, workDir string) (*acpSession, error) {
	if strings.TrimSpace(a.cfg.Agent.Command) == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "agent command is required"}
	}

	cmd := exec.Command(a.cfg.Agent.Command, a.cfg.Agent.Args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Env = buildProcessEnv(a.cfg.Agent.EnvAllowlist)

	stderr := newCappedBuffer(maxStderrBytes)
	cmd.Stderr = stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, &AgentError{Kind: ErrorProcessCrash, Message: "failed to open stdin pipe", Err: err}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, &AgentError{Kind: ErrorProcessCrash, Message: "failed to open stdout pipe", Err: err}
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, &AgentError{Kind: ErrorProcessCrash, Message: "failed to start ACP subprocess", Err: err}
	}

	sess := &acpSession{
		sessionID:    sessionID,
		cmd:          cmd,
		stdin:        stdin,
		stdout:       stdout,
		stderr:       stderr,
		events:       make(chan AgentEvent, eventChannelBuffer),
		pendingRPC:   make(map[string]chan rpcResponse),
		pendingPerms: make(map[string]pendingPermission),
		stopCh:       make(chan struct{}),
		done:         make(chan struct{}),
	}

	go sess.readLoop()
	return sess, nil
}

type acpSession struct {
	sessionID string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderr    *cappedBuffer
	events    chan AgentEvent

	writeMu sync.Mutex

	mu              sync.Mutex
	nativeSessionID string
	nextRPCID       int64
	nextPermID      int64
	pendingRPC      map[string]chan rpcResponse
	pendingPerms    map[string]pendingPermission
	closed          bool
	stopping        bool
	suppressUpdates bool
	termErr         error

	stopOnce sync.Once
	stopCh   chan struct{}
	done     chan struct{}
}

type pendingPermission struct {
	rpcID   json.RawMessage
	options []PermissionOption
}

func (s *acpSession) setNativeSessionID(id string) {
	s.mu.Lock()
	s.nativeSessionID = id
	s.mu.Unlock()
}

func (s *acpSession) getNativeSessionID() string {
	s.mu.Lock()
	id := s.nativeSessionID
	s.mu.Unlock()
	return id
}

func (s *acpSession) setSuppressUpdates(suppress bool) {
	s.mu.Lock()
	s.suppressUpdates = suppress
	s.mu.Unlock()
}

func (s *acpSession) updatesSuppressed() bool {
	s.mu.Lock()
	suppress := s.suppressUpdates
	s.mu.Unlock()
	return suppress
}

func (s *acpSession) initialize(ctx context.Context) (initializeResult, error) {
	var res initializeResult
	err := s.callRPC(ctx, "initialize", initializeParams{
		ProtocolVersion: acpProtocolVersion,
		ClientInfo: clientInfo{
			Name:    "roam",
			Version: "0.1.0",
		},
	}, &res)
	return res, err
}

func (s *acpSession) callRPC(ctx context.Context, method string, params any, out any) error {
	s.mu.Lock()
	if s.closed {
		err := s.termErr
		s.mu.Unlock()
		if err != nil {
			return err
		}
		return &AgentError{Kind: ErrorProcessCrash, Message: "ACP session is closed"}
	}
	s.nextRPCID++
	id := s.nextRPCID
	key := strconv.FormatInt(id, 10)
	respCh := make(chan rpcResponse, 1)
	s.pendingRPC[key] = respCh
	s.mu.Unlock()

	if err := s.writeFrame(rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}); err != nil {
		s.mu.Lock()
		delete(s.pendingRPC, key)
		s.mu.Unlock()
		return &AgentError{Kind: ErrorProcessCrash, Message: fmt.Sprintf("write %s failed", method), Err: err}
	}

	select {
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pendingRPC, key)
		s.mu.Unlock()
		return ctx.Err()
	case resp := <-respCh:
		if resp.err != nil {
			return resp.err
		}
		if out != nil && len(resp.result) > 0 {
			if err := json.Unmarshal(resp.result, out); err != nil {
				return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("invalid %s result", method), Err: err}
			}
		}
		return nil
	}
}

func (s *acpSession) respondPermission(ctx context.Context, reply PermissionReply) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	pending, ok := s.pendingPerms[reply.PermissionID]
	closed := s.closed
	termErr := s.termErr
	if !ok {
		s.mu.Unlock()
		if closed && termErr != nil {
			return termErr
		}
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown permission_id %q", reply.PermissionID)}
	}

	outcome, err := resolvePermissionOutcome(reply, pending.options)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	delete(s.pendingPerms, reply.PermissionID)
	s.mu.Unlock()

	if err := s.writeFrame(rpcResultResponse{
		JSONRPC: "2.0",
		ID:      pending.rpcID,
		Result:  permissionResult{Outcome: outcome},
	}); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to write permission response", Err: err}
	}
	return nil
}

func (s *acpSession) writeFrame(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = s.stdin.Write(data)
	return err
}

func (s *acpSession) readLoop() {
	var loopErr error
	defer func() {
		s.finish(loopErr)
	}()

	scanner := bufio.NewScanner(s.stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxFrameBytes)

	consecutiveMalformed := 0
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var env rpcEnvelope
		if err := json.Unmarshal(line, &env); err != nil || !isValidEnvelope(&env) {
			consecutiveMalformed++
			if consecutiveMalformed >= maxConsecutiveMalformedFrames {
				loopErr = &AgentError{
					Kind:    ErrorProtocol,
					Message: fmt.Sprintf("%d consecutive malformed JSON-RPC frames", consecutiveMalformed),
				}
				s.emit(AgentEvent{
					Type:            EventError,
					SessionID:       s.sessionID,
					NativeSessionID: s.getNativeSessionID(),
					Error:           loopErr.(*AgentError),
				})
				s.terminateProcess()
				return
			}
			continue
		}
		consecutiveMalformed = 0

		s.dispatchEnvelope(&env)
	}

	if err := scanner.Err(); err != nil && !s.isStopping() {
		loopErr = &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed reading ACP stdout",
			Err:     err,
		}
		s.terminateProcess()
	}
}

func (s *acpSession) dispatchEnvelope(env *rpcEnvelope) {
	if env.Method == "" {
		s.handleResponse(env)
		return
	}
	if len(env.ID) > 0 && string(bytes.TrimSpace(env.ID)) != "null" {
		s.handleServerRequest(env)
		return
	}
	s.handleNotification(env)
}

func (s *acpSession) handleResponse(env *rpcEnvelope) {
	key := normalizeRPCID(env.ID)
	s.mu.Lock()
	ch, ok := s.pendingRPC[key]
	if ok {
		delete(s.pendingRPC, key)
	}
	s.mu.Unlock()
	if !ok {
		return
	}

	if env.Error != nil {
		agentErr := mapRPCError(env.Error)
		s.emit(AgentEvent{
			Type:            EventError,
			SessionID:       s.sessionID,
			NativeSessionID: s.getNativeSessionID(),
			Error:           agentErr,
		})
		ch <- rpcResponse{err: agentErr}
		return
	}
	ch <- rpcResponse{result: env.Result}
}

func (s *acpSession) handleNotification(env *rpcEnvelope) {
	if env.Method != "session/update" || s.updatesSuppressed() {
		return
	}
	var params sessionUpdateParams
	if err := json.Unmarshal(env.Params, &params); err != nil {
		return
	}
	if params.Update.Content == nil || params.Update.Content.Text == "" {
		return
	}

	stream := "agent"
	if params.Update.SessionUpdate == "agent_thought_chunk" {
		stream = "thought"
	}

	s.emit(AgentEvent{
		Type:            EventChunk,
		SessionID:       s.sessionID,
		NativeSessionID: s.getNativeSessionID(),
		Chunk: &Chunk{
			Stream: stream,
			Text:   params.Update.Content.Text,
		},
	})
}

func (s *acpSession) handleServerRequest(env *rpcEnvelope) {
	if env.Method != "session/request_permission" {
		_ = s.writeFrame(rpcErrorResponse{
			JSONRPC: "2.0",
			ID:      env.ID,
			Error: rpcError{
				Code:    -32601,
				Message: fmt.Sprintf("method not found: %s", env.Method),
			},
		})
		return
	}
	var params requestPermissionParams
	if err := json.Unmarshal(env.Params, &params); err != nil {
		_ = s.writeFrame(rpcErrorResponse{
			JSONRPC: "2.0",
			ID:      env.ID,
			Error: rpcError{
				Code:    -32602,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		})
		return
	}

	options := make([]PermissionOption, 0, len(params.Options))
	for _, opt := range params.Options {
		options = append(options, PermissionOption{
			OptionID: opt.OptionID,
			Name:     opt.Name,
			Kind:     opt.Kind,
		})
	}

	rawID := append(json.RawMessage(nil), env.ID...)
	s.mu.Lock()
	s.nextPermID++
	permID := fmt.Sprintf("perm-%d", s.nextPermID)
	s.pendingPerms[permID] = pendingPermission{
		rpcID:   rawID,
		options: options,
	}
	s.mu.Unlock()

	s.emit(AgentEvent{
		Type:            EventPermission,
		SessionID:       s.sessionID,
		NativeSessionID: s.getNativeSessionID(),
		Permission: &PermissionRequest{
			ID:         permID,
			ToolCallID: params.ToolCall.ToolCallID,
			Title:      params.ToolCall.Title,
			Kind:       params.ToolCall.Kind,
			Options:    options,
		},
	})
}

func (s *acpSession) emit(ev AgentEvent) {
	select {
	case s.events <- ev:
	case <-s.stopCh:
	}
}

func (s *acpSession) isStopping() bool {
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	return stopping
}

func (s *acpSession) terminateProcess() {
	s.writeMu.Lock()
	_ = s.stdin.Close()
	s.writeMu.Unlock()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

func (s *acpSession) finish(loopErr error) {
	waitErr := s.cmd.Wait()

	s.mu.Lock()
	stopping := s.stopping
	termErr := loopErr
	if termErr == nil {
		if stopping {
			termErr = &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
		} else {
			msg := "ACP subprocess exited unexpectedly"
			if stderrText := strings.TrimSpace(s.stderr.String()); stderrText != "" {
				msg = fmt.Sprintf("%s: %s", msg, stderrText)
			}
			termErr = &AgentError{Kind: ErrorProcessCrash, Message: msg, Err: waitErr}
		}
	}
	s.closed = true
	s.termErr = termErr
	pending := s.pendingRPC
	s.pendingRPC = nil
	s.pendingPerms = nil
	s.mu.Unlock()

	for _, ch := range pending {
		ch <- rpcResponse{err: termErr}
	}

	close(s.events)
	close(s.done)
}

func (s *acpSession) stop(ctx context.Context) error {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		s.mu.Unlock()
		close(s.stopCh)

		s.writeMu.Lock()
		_ = s.stdin.Close()
		s.writeMu.Unlock()
	})

	select {
	case <-s.done:
		return nil
	default:
	}

	timer := time.NewTimer(stopGraceTimeout)
	defer timer.Stop()

	select {
	case <-s.done:
		return nil
	case <-timer.C:
		s.terminateProcess()
	case <-ctx.Done():
		s.terminateProcess()
		<-s.done
		return ctx.Err()
	}

	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
