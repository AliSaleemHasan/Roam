package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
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

var defaultSafeEnvVars = []string{
	"PATH",
	"HOME",
	"TMPDIR",
	"TERM",
	"LANG",
}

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
	if !initRes.AgentCapabilities.LoadSession {
		_ = sess.stop(ctx)
		return nil, &AgentError{Kind: ErrorProtocol, Message: "agent does not support session/load"}
	}

	err = sess.callRPC(ctx, "session/load", sessionLoadParams{
		SessionID:  req.NativeSessionID,
		Cwd:        req.WorkDir,
		MCPServers: mergeMCPServers(a.cfg.MCPServers, req.MCPServers),
	}, nil)
	if err != nil {
		_ = sess.stop(ctx)
		return nil, err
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
	termErr         error

	stopOnce sync.Once
	stopCh   chan struct{}
	done     chan struct{}
}

type pendingPermission struct {
	rpcID   json.RawMessage
	options []PermissionOption
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResultResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
}

type rpcErrorResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcError        `json:"error"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	result json.RawMessage
	err    error
}

type initializeParams struct {
	ProtocolVersion    int        `json:"protocolVersion"`
	ClientCapabilities struct{}   `json:"clientCapabilities"`
	ClientInfo         clientInfo `json:"clientInfo"`
}

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type initializeResult struct {
	ProtocolVersion   int `json:"protocolVersion"`
	AgentCapabilities struct {
		LoadSession bool `json:"loadSession"`
	} `json:"agentCapabilities"`
}

type sessionNewParams struct {
	Cwd        string            `json:"cwd"`
	MCPServers []MCPServerConfig `json:"mcpServers"`
}

type sessionNewResult struct {
	SessionID string `json:"sessionId"`
}

type sessionLoadParams struct {
	SessionID  string            `json:"sessionId"`
	Cwd        string            `json:"cwd"`
	MCPServers []MCPServerConfig `json:"mcpServers"`
}

type promptContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type sessionPromptParams struct {
	SessionID string          `json:"sessionId"`
	Prompt    []promptContent `json:"prompt"`
}

type sessionUpdateParams struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		SessionUpdate string `json:"sessionUpdate"`
		Content       *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content,omitempty"`
	} `json:"update"`
}

type requestPermissionParams struct {
	SessionID string `json:"sessionId"`
	ToolCall  struct {
		ToolCallID string `json:"toolCallId"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
		Status     string `json:"status"`
	} `json:"toolCall"`
	Options []struct {
		OptionID string `json:"optionId"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
	} `json:"options"`
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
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
	if ok {
		delete(s.pendingPerms, reply.PermissionID)
	}
	closed := s.closed
	termErr := s.termErr
	s.mu.Unlock()

	if !ok {
		if closed && termErr != nil {
			return termErr
		}
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown permission_id %q", reply.PermissionID)}
	}

	outcome, err := resolvePermissionOutcome(reply, pending.options)
	if err != nil {
		return err
	}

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
		ch <- rpcResponse{err: mapRPCError(env.Error)}
		return
	}
	ch <- rpcResponse{result: env.Result}
}

func (s *acpSession) handleNotification(env *rpcEnvelope) {
	if env.Method != "session/update" {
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

func isValidEnvelope(env *rpcEnvelope) bool {
	if env.JSONRPC != "2.0" {
		return false
	}
	hasID := len(bytes.TrimSpace(env.ID)) > 0
	return env.Method != "" || hasID
}

func normalizeRPCID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if unquoted, err := strconv.Unquote(trimmed); err == nil {
		return unquoted
	}
	return trimmed
}

func mapRPCError(rpcErr *rpcError) *AgentError {
	lower := strings.ToLower(rpcErr.Message)
	kind := ErrorProtocol
	switch {
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "429"):
		kind = ErrorRateLimited
	case strings.Contains(lower, "token") && strings.Contains(lower, "limit"):
		kind = ErrorTokenLimit
	case strings.Contains(lower, "auth") || strings.Contains(lower, "unauthorized"):
		kind = ErrorAuth
	}
	return &AgentError{
		Kind:    kind,
		Message: fmt.Sprintf("json-rpc error %d: %s", rpcErr.Code, rpcErr.Message),
	}
}

func resolvePermissionOutcome(reply PermissionReply, options []PermissionOption) (permissionOutcome, error) {
	if reply.OptionID != "" {
		return permissionOutcome{Outcome: "selected", OptionID: reply.OptionID}, nil
	}

	switch reply.Decision {
	case PermissionAllow:
		if optID, ok := findPermissionOption(options, "allow_once", "allow"); ok {
			return permissionOutcome{Outcome: "selected", OptionID: optID}, nil
		}
		return permissionOutcome{}, &AgentError{Kind: ErrorProtocol, Message: "no allow option available for permission request"}
	case PermissionDeny:
		if optID, ok := findPermissionOption(options, "reject_once", "reject"); ok {
			return permissionOutcome{Outcome: "selected", OptionID: optID}, nil
		}
		return permissionOutcome{Outcome: "cancelled"}, nil
	default:
		return permissionOutcome{}, &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unsupported permission decision %q", reply.Decision)}
	}
}

func findPermissionOption(options []PermissionOption, preferredKind, kindPrefix string) (string, bool) {
	for _, opt := range options {
		if opt.Kind == preferredKind {
			return opt.OptionID, true
		}
	}
	for _, opt := range options {
		if strings.HasPrefix(opt.Kind, kindPrefix) {
			return opt.OptionID, true
		}
	}
	for _, opt := range options {
		if strings.Contains(strings.ToLower(opt.OptionID), kindPrefix) {
			return opt.OptionID, true
		}
	}
	return "", false
}

func mergeMCPServers(base, override []MCPServerConfig) []MCPServerConfig {
	merged := make([]MCPServerConfig, 0, len(base)+len(override))
	seen := make(map[string]int, len(base)+len(override))

	appendServer := func(srv MCPServerConfig) {
		if idx, exists := seen[srv.Name]; exists && srv.Name != "" {
			merged[idx] = srv
			return
		}
		if srv.Name != "" {
			seen[srv.Name] = len(merged)
		}
		merged = append(merged, srv)
	}

	for _, srv := range base {
		appendServer(srv)
	}
	for _, srv := range override {
		appendServer(srv)
	}
	return merged
}

func buildProcessEnv(allowlist []string) []string {
	env := make([]string, 0, len(defaultSafeEnvVars)+len(allowlist))
	seen := make(map[string]struct{}, len(defaultSafeEnvVars)+len(allowlist))

	addKey := func(key string) {
		key = strings.TrimSpace(key)
		if key == "" {
			return
		}
		if _, dup := seen[key]; dup {
			return
		}
		if val, ok := os.LookupEnv(key); ok {
			seen[key] = struct{}{}
			env = append(env, key+"="+val)
		}
	}

	for _, key := range defaultSafeEnvVars {
		addKey(key)
	}
	for _, key := range allowlist {
		addKey(key)
	}
	return env
}

type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newCappedBuffer(max int) *cappedBuffer {
	return &cappedBuffer{max: max}
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if remaining := b.max - b.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
