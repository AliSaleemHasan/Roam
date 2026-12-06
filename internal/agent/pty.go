package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	ptyReadBufferSize    = 4096
	ptyPromptBufferLimit = 4096
	ptyStopGraceTimeout  = 500 * time.Millisecond
	ptyDefaultRows       = 32
	ptyDefaultCols       = 100
	ptyMinWinsize        = 1
	ptyMaxWinsize        = 500
	ptyReadyTimeout      = 1500 * time.Millisecond
	ptyReadySettle       = 100 * time.Millisecond
	ptySubmitPause       = 50 * time.Millisecond
)

// ErrWinsizeOutOfRange is returned when rows or cols are outside 1..500.
var ErrWinsizeOutOfRange = errors.New("terminal rows and cols must be between 1 and 500")

type PTYConfig struct {
	Agent     config.AgentSpec
	StripANSI bool
}

type PTYAdapter struct {
	cfg      PTYConfig
	mu       sync.RWMutex
	sessions map[string]*ptySession
}

var (
	_ AgentProvider = (*PTYAdapter)(nil)
	_ PTYResizer    = (*PTYAdapter)(nil)
)

func NewPTYAdapter(cfg PTYConfig) *PTYAdapter {
	return &PTYAdapter{
		cfg:      cfg,
		sessions: make(map[string]*ptySession),
	}
}

func (a *PTYAdapter) StartSession(ctx context.Context, req StartRequest) (*SessionHandle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.SessionID == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "session_id is required"}
	}
	if strings.TrimSpace(a.cfg.Agent.Command) == "" {
		return nil, &AgentError{Kind: ErrorProtocol, Message: "agent command is required"}
	}
	if a.sessionExists(req.SessionID) {
		return nil, &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("session %q already active", req.SessionID)}
	}

	var promptRe *regexp.Regexp
	if a.cfg.Agent.PromptRegex != "" {
		var err error
		promptRe, err = regexp.Compile(a.cfg.Agent.PromptRegex)
		if err != nil {
			return nil, &AgentError{Kind: ErrorProtocol, Message: "invalid prompt_regex", Err: err}
		}
	}

	args := buildPTYArgs(a.cfg.Agent.Args, req.ModelID)
	cmd := exec.Command(a.cfg.Agent.Command, args...)
	if req.WorkDir != "" {
		cmd.Dir = req.WorkDir
	}
	cmd.Env = buildProcessEnv(a.cfg.Agent.EnvAllowlist)

	ptmx, err := pty.StartWithAttrs(cmd, &pty.Winsize{Rows: ptyDefaultRows, Cols: ptyDefaultCols}, &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
	})
	if err != nil {
		return nil, &AgentError{Kind: ErrorProcessCrash, Message: "failed to start PTY subprocess", Err: err}
	}

	sess := &ptySession{
		sessionID:    req.SessionID,
		cmd:          cmd,
		ptmx:         ptmx,
		pgid:         cmd.Process.Pid,
		stripANSI:    a.cfg.StripANSI,
		promptRe:     promptRe,
		events:       make(chan AgentEvent, eventChannelBuffer),
		pendingPerms: make(map[string]struct{}),
		firstOutput:  make(chan struct{}),
		stopCh:       make(chan struct{}),
		done:         make(chan struct{}),
	}

	go sess.readLoop()

	if err := a.registerSession(req.SessionID, sess); err != nil {
		_ = sess.stop(context.Background())
		return nil, err
	}

	if req.InitialPrompt != "" {
		if err := sess.waitForReady(ctx); err != nil {
			_ = a.Stop(context.Background(), req.SessionID)
			return nil, err
		}
		if err := sess.writeLine(ctx, req.InitialPrompt); err != nil {
			_ = a.Stop(context.Background(), req.SessionID)
			return nil, err
		}
	}

	return &SessionHandle{
		SessionID: req.SessionID,
		Events:    sess.events,
	}, nil
}

func buildPTYArgs(baseArgs []string, modelID string) []string {
	args := slices.Clone(baseArgs)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" || hasModelFlag(args) {
		return args
	}
	return append(args, "--model", modelID)
}

func hasModelFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--model" || strings.HasPrefix(arg, "--model=") || arg == "-m" || strings.HasPrefix(arg, "-m=") {
			return true
		}
	}
	return false
}

func (a *PTYAdapter) SendInput(ctx context.Context, sessionID string, input Input) error {
	if input.Audio != nil && input.Text == "" {
		return &AgentError{Kind: ErrorProtocol, Message: "selected model does not support audio input"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}
	if input.Raw {
		return sess.writeRaw(input.Text)
	}
	return sess.writeLine(ctx, input.Text)
}

func (a *PTYAdapter) Resize(ctx context.Context, sessionID string, rows, cols uint16) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if rows < ptyMinWinsize || rows > ptyMaxWinsize || cols < ptyMinWinsize || cols > ptyMaxWinsize {
		return ErrWinsizeOutOfRange
	}
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}
	return sess.resize(rows, cols)
}

func (a *PTYAdapter) Resume(ctx context.Context, req ResumeRequest) (*SessionHandle, error) {
	return nil, &AgentError{Kind: ErrorProtocol, Message: "PTY adapter does not support session resume"}
}

func (a *PTYAdapter) RespondPermission(ctx context.Context, sessionID string, reply PermissionReply) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}
	return sess.respondPermission(ctx, reply)
}

func (a *PTYAdapter) Stop(ctx context.Context, sessionID string) error {
	a.mu.Lock()
	sess, ok := a.sessions[sessionID]
	delete(a.sessions, sessionID)
	a.mu.Unlock()
	if !ok {
		return nil
	}
	return sess.stop(ctx)
}

func (a *PTYAdapter) sessionExists(sessionID string) bool {
	a.mu.RLock()
	_, ok := a.sessions[sessionID]
	a.mu.RUnlock()
	return ok
}

func (a *PTYAdapter) getSession(sessionID string) (*ptySession, bool) {
	a.mu.RLock()
	sess, ok := a.sessions[sessionID]
	a.mu.RUnlock()
	return sess, ok
}

func (a *PTYAdapter) registerSession(sessionID string, sess *ptySession) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.sessions[sessionID]; exists {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("session %q already active", sessionID)}
	}
	a.sessions[sessionID] = sess
	return nil
}

type ptySession struct {
	sessionID string
	cmd       *exec.Cmd
	ptmx      *os.File
	pgid      int
	stripANSI bool
	promptRe  *regexp.Regexp
	events    chan AgentEvent

	writeMu sync.Mutex

	mu           sync.Mutex
	nextPermID   int64
	pendingPerms map[string]struct{}
	closed       bool
	stopping     bool
	termErr      error

	closeOnce   sync.Once
	stopOnce    sync.Once
	outputOnce  sync.Once
	firstOutput chan struct{}
	stopCh      chan struct{}
	done        chan struct{}
}

func (s *ptySession) closedErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		return nil
	}
	if s.termErr != nil {
		return s.termErr
	}
	return &AgentError{Kind: ErrorProcessCrash, Message: "PTY session is closed"}
}

func (s *ptySession) noteOutput() {
	s.outputOnce.Do(func() {
		close(s.firstOutput)
	})
}

func (s *ptySession) waitForReady(ctx context.Context) error {
	deadline := time.Now().Add(ptyReadyTimeout)
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.stopCh:
		return &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	case <-s.firstOutput:
	case <-timer.C:
		return nil
	}

	remain := time.Until(deadline)
	if remain <= 0 {
		return nil
	}
	settle := ptyReadySettle
	if remain < settle {
		settle = remain
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(settle)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.stopCh:
		return &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	case <-timer.C:
		return nil
	}
}

func (s *ptySession) writeRaw(text string) error {
	if err := s.closedErr(); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.ptmx.Write([]byte(text)); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to write PTY input", Err: err}
	}
	return nil
}

func (s *ptySession) writeLine(ctx context.Context, text string) error {
	if err := s.closedErr(); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := io.WriteString(s.ptmx, text); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to write PTY input", Err: err}
	}
	timer := time.NewTimer(ptySubmitPause)
	select {
	case <-timer.C:
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-s.stopCh:
		timer.Stop()
		return &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
	}
	if _, err := s.ptmx.Write([]byte{'\r'}); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to write PTY input", Err: err}
	}
	return nil
}

func (s *ptySession) resize(rows, cols uint16) error {
	if err := s.closedErr(); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := pty.Setsize(s.ptmx, &pty.Winsize{Rows: rows, Cols: cols}); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to resize PTY", Err: err}
	}
	return nil
}

func (s *ptySession) respondPermission(ctx context.Context, reply PermissionReply) error {
	payload, err := resolvePTYPermissionText(reply)
	if err != nil {
		return err
	}

	s.mu.Lock()
	_, ok := s.pendingPerms[reply.PermissionID]
	closed := s.closed
	termErr := s.termErr
	if !ok {
		s.mu.Unlock()
		if closed && termErr != nil {
			return termErr
		}
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown permission_id %q", reply.PermissionID)}
	}
	delete(s.pendingPerms, reply.PermissionID)
	s.mu.Unlock()

	return s.writeLine(ctx, payload)
}

func resolvePTYPermissionText(reply PermissionReply) (string, error) {
	if reply.Text != "" {
		return reply.Text, nil
	}
	switch reply.Decision {
	case PermissionAllow:
		return "y", nil
	case PermissionDeny:
		return "n", nil
	default:
		return "", &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unsupported permission decision %q", reply.Decision)}
	}
}

func (s *ptySession) readLoop() {
	var loopErr error
	defer func() {
		s.finish(loopErr)
	}()

	buf := make([]byte, ptyReadBufferSize)
	var escTail string
	var promptWindow string

	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			s.noteOutput()
			raw := string(buf[:n])
			var cleaned string
			if s.stripANSI || s.promptRe != nil {
				cleaned, escTail = stripANSIStreaming(escTail + raw)
			}

			out := raw
			if s.stripANSI {
				out = cleaned
			}
			if out != "" {
				s.emit(AgentEvent{
					Type:      EventChunk,
					SessionID: s.sessionID,
					Chunk: &Chunk{
						Stream: "terminal",
						Text:   out,
					},
				})
			}

			if s.promptRe != nil && cleaned != "" {
				promptWindow = s.detectPrompts(promptWindow + cleaned)
			}
		}

		if err != nil {
			if isExpectedPTYReadErr(err) || s.isStopping() {
				return
			}
			loopErr = &AgentError{Kind: ErrorProcessCrash, Message: "failed reading PTY output", Err: err}
			s.signalGroup(syscall.SIGKILL)
			return
		}
	}
}

func isExpectedPTYReadErr(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed)
}

func (s *ptySession) detectPrompts(window string) string {
	for {
		loc := s.promptRe.FindStringIndex(window)
		if loc == nil || loc[0] == loc[1] {
			break
		}

		segment := window[:loc[1]]
		if idx := strings.LastIndexByte(segment, '\n'); idx >= 0 {
			segment = segment[idx+1:]
		}
		promptText := strings.TrimSpace(segment)
		window = window[loc[1]:]

		s.mu.Lock()
		s.nextPermID++
		permID := fmt.Sprintf("perm-%d", s.nextPermID)
		s.pendingPerms[permID] = struct{}{}
		s.mu.Unlock()

		s.emit(AgentEvent{
			Type:      EventPermission,
			SessionID: s.sessionID,
			Permission: &PermissionRequest{
				ID:     permID,
				Kind:   "pty_prompt",
				Prompt: promptText,
			},
		})
	}

	if len(window) > ptyPromptBufferLimit {
		window = window[len(window)-ptyPromptBufferLimit:]
	}
	return window
}

func (s *ptySession) emit(ev AgentEvent) {
	select {
	case s.events <- ev:
	case <-s.stopCh:
	}
}

func (s *ptySession) isStopping() bool {
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	return stopping
}

func (s *ptySession) signalGroup(sig syscall.Signal) {
	if s.pgid > 0 {
		_ = syscall.Kill(-s.pgid, sig)
	}
}

func (s *ptySession) closePTY() {
	s.closeOnce.Do(func() {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		_ = s.ptmx.Close()
	})
}

func (s *ptySession) finish(loopErr error) {
	s.closePTY()
	waitErr := s.cmd.Wait()

	s.mu.Lock()
	stopping := s.stopping
	termErr := loopErr
	if termErr == nil {
		if stopping {
			termErr = &AgentError{Kind: ErrorUserStopped, Message: "session stopped"}
		} else if waitErr != nil {
			termErr = &AgentError{Kind: ErrorProcessCrash, Message: "PTY subprocess exited unexpectedly", Err: waitErr}
		}
	}
	s.closed = true
	s.termErr = termErr
	s.pendingPerms = nil
	s.mu.Unlock()

	close(s.events)
	close(s.done)
}

func (s *ptySession) stop(ctx context.Context) error {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		s.mu.Unlock()
		close(s.stopCh)
		s.signalGroup(syscall.SIGINT)
	})

	select {
	case <-s.done:
		return nil
	default:
	}

	timer := time.NewTimer(ptyStopGraceTimeout)
	defer timer.Stop()

	select {
	case <-s.done:
		return nil
	case <-timer.C:
		s.signalGroup(syscall.SIGKILL)
		s.closePTY()
	case <-ctx.Done():
		s.signalGroup(syscall.SIGKILL)
		s.closePTY()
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
