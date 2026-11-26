package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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
)

type PTYConfig struct {
	Agent     config.AgentSpec
	StripANSI bool
}

type PTYAdapter struct {
	cfg      PTYConfig
	mu       sync.RWMutex
	sessions map[string]*ptySession
}

var _ AgentProvider = (*PTYAdapter)(nil)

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

	cmd := exec.Command(a.cfg.Agent.Command, a.cfg.Agent.Args...)
	if req.WorkDir != "" {
		cmd.Dir = req.WorkDir
	}
	cmd.Env = buildProcessEnv(a.cfg.Agent.EnvAllowlist)

	ptmx, err := pty.StartWithAttrs(cmd, nil, &syscall.SysProcAttr{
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
		stopCh:       make(chan struct{}),
		done:         make(chan struct{}),
	}

	go sess.readLoop()

	if err := a.registerSession(req.SessionID, sess); err != nil {
		_ = sess.stop(context.Background())
		return nil, err
	}

	if req.InitialPrompt != "" {
		if err := sess.writeLine(req.InitialPrompt); err != nil {
			_ = a.Stop(context.Background(), req.SessionID)
			return nil, err
		}
	}

	return &SessionHandle{
		SessionID: req.SessionID,
		Events:    sess.events,
	}, nil
}

func (a *PTYAdapter) SendInput(ctx context.Context, sessionID string, input Input) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sess, ok := a.getSession(sessionID)
	if !ok {
		return &AgentError{Kind: ErrorProtocol, Message: fmt.Sprintf("unknown session %q", sessionID)}
	}
	return sess.writeLine(input.Text)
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
	return sess.respondPermission(reply)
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

	closeOnce sync.Once
	stopOnce  sync.Once
	stopCh    chan struct{}
	done      chan struct{}
}

func (s *ptySession) writeLine(text string) error {
	s.mu.Lock()
	if s.closed {
		err := s.termErr
		s.mu.Unlock()
		if err != nil {
			return err
		}
		return &AgentError{Kind: ErrorProcessCrash, Message: "PTY session is closed"}
	}
	s.mu.Unlock()

	if !strings.HasSuffix(text, "\n") && !strings.HasSuffix(text, "\r") {
		text += "\n"
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := io.WriteString(s.ptmx, text); err != nil {
		return &AgentError{Kind: ErrorProcessCrash, Message: "failed to write PTY input", Err: err}
	}
	return nil
}

func (s *ptySession) respondPermission(reply PermissionReply) error {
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

	return s.writeLine(payload)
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
		if loc == nil {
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

func stripANSIStreaming(input string) (string, string) {
	var b strings.Builder
	b.Grow(len(input))

	for i := 0; i < len(input); {
		ch := input[i]
		if ch == 0x1b {
			if i+1 >= len(input) {
				return b.String(), input[i:]
			}
			next := input[i+1]
			switch next {
			case '[':
				end := i + 2
				for end < len(input) && (input[end] < 0x40 || input[end] > 0x7e) {
					end++
				}
				if end >= len(input) {
					if len(input)-i < 64 {
						return b.String(), input[i:]
					}
					i += 2
					continue
				}
				i = end + 1
				continue
			case ']':
				end := i + 2
				found := false
				for end < len(input) {
					if input[end] == 0x07 {
						i = end + 1
						found = true
						break
					}
					if input[end] == 0x1b && end+1 < len(input) && input[end+1] == '\\' {
						i = end + 2
						found = true
						break
					}
					end++
				}
				if !found {
					if len(input)-i < 256 {
						return b.String(), input[i:]
					}
					i += 2
				}
				continue
			default:
				i += 2
				continue
			}
		}

		if ch == '\r' || ch == 0x7f || (ch < 0x20 && ch != '\n' && ch != '\t') {
			i++
			continue
		}

		b.WriteByte(ch)
		i++
	}

	return b.String(), ""
}
