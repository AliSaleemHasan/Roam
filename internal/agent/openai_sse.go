package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxSSELineBytes       = 4 * 1024 * 1024
	maxToolCallsPerStream = 256
)

type idleTimeoutReader struct {
	r       io.Reader
	timeout time.Duration
	timer   *time.Timer
}

func (ir *idleTimeoutReader) Read(p []byte) (int, error) {
	n, err := ir.r.Read(p)
	if n > 0 {
		ir.timer.Reset(ir.timeout)
	}
	return n, err
}

type sseChunk struct {
	Error   *openAIErrorPayload `json:"error,omitempty"`
	Choices []sseChoice         `json:"choices"`
}

type sseChoice struct {
	Index        int      `json:"index"`
	Delta        sseDelta `json:"delta"`
	FinishReason *string  `json:"finish_reason"`
}

type sseDelta struct {
	Role      string             `json:"role,omitempty"`
	Content   string             `json:"content,omitempty"`
	ToolCalls []sseToolCallDelta `json:"tool_calls,omitempty"`
}

type sseToolCallDelta struct {
	Index    int              `json:"index"`
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"`
	Function ToolCallFunction `json:"function"`
}

type streamAccumulator struct {
	content      strings.Builder
	finishReason string
	toolCalls    []ToolCall
}

func (a *streamAccumulator) applyToolCallDelta(tc sseToolCallDelta) error {
	if tc.Index < 0 {
		return nil
	}
	if tc.Index >= maxToolCallsPerStream {
		return &AgentError{
			Kind:    ErrorProtocol,
			Message: fmt.Sprintf("tool call index %d exceeds maximum allowed (%d)", tc.Index, maxToolCallsPerStream),
		}
	}
	for len(a.toolCalls) <= tc.Index {
		a.toolCalls = append(a.toolCalls, ToolCall{})
	}
	dst := &a.toolCalls[tc.Index]
	if tc.ID != "" {
		dst.ID = tc.ID
	}
	if tc.Type != "" {
		dst.Type = tc.Type
	}
	if tc.Function.Name != "" {
		dst.Function.Name += tc.Function.Name
	}
	if tc.Function.Arguments != "" {
		dst.Function.Arguments += tc.Function.Arguments
	}
	return nil
}

func (a *streamAccumulator) result() *StreamResult {
	return &StreamResult{
		Content:      a.content.String(),
		FinishReason: a.finishReason,
		ToolCalls:    a.toolCalls,
	}
}

func (c *OpenAIClient) readSSEStream(
	parentCtx context.Context,
	cancelReq context.CancelFunc,
	body io.Reader,
	sessionID string,
	onEvent func(AgentEvent),
) (*StreamResult, error) {
	idleTimeout := c.idleTimeout()
	var idleTimedOut atomic.Bool
	timer := time.AfterFunc(idleTimeout, func() {
		idleTimedOut.Store(true)
		cancelReq()
	})
	defer timer.Stop()

	br := bufio.NewReaderSize(&idleTimeoutReader{
		r:       body,
		timeout: idleTimeout,
		timer:   timer,
	}, 32*1024)

	var acc streamAccumulator
	var dataLines []string
	var dataBytes int

	flush := func() (done bool, err error) {
		if len(dataLines) == 0 {
			return false, nil
		}
		raw := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		dataBytes = 0
		if raw == "" {
			return false, nil
		}
		if raw == "[DONE]" {
			return true, nil
		}
		return false, c.processSSEFrame(raw, sessionID, &acc, onEvent)
	}

	for {
		line, err := readBoundedLine(br, maxSSELineBytes)
		if err != nil && !errors.Is(err, io.EOF) {
			if idleTimedOut.Load() {
				return acc.result(), &AgentError{
					Kind:    ErrorNetwork,
					Message: fmt.Sprintf("stream idle timeout after %s", idleTimeout),
				}
			}
			if parentCtx.Err() != nil {
				return acc.result(), classifyContextError(parentCtx.Err())
			}
			var agentErr *AgentError
			if errors.As(err, &agentErr) {
				return acc.result(), agentErr
			}
			return acc.result(), &AgentError{
				Kind:    ErrorNetwork,
				Message: sanitizeErrorMessage(err.Error(), c.cfg.APIKey),
			}
		}

		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			done, ferr := flush()
			if ferr != nil {
				return acc.result(), ferr
			}
			if done {
				break
			}
		} else if !strings.HasPrefix(trimmed, ":") {
			if payload, ok := strings.CutPrefix(trimmed, "data:"); ok {
				payload = strings.TrimPrefix(payload, " ")
				if dataBytes+len(payload) > maxSSELineBytes {
					return acc.result(), &AgentError{
						Kind:    ErrorProtocol,
						Message: "SSE frame exceeds maximum allowed size",
					}
				}
				dataBytes += len(payload)
				dataLines = append(dataLines, payload)
			}
		}

		if errors.Is(err, io.EOF) {
			if _, ferr := flush(); ferr != nil {
				return acc.result(), ferr
			}
			break
		}
	}

	res := acc.result()
	if res.FinishReason == "length" {
		return res, &AgentError{
			Kind:    ErrorTokenLimit,
			Message: "completion stopped due to token limit (finish_reason=length)",
		}
	}
	return res, nil
}

func (c *OpenAIClient) processSSEFrame(
	raw string,
	sessionID string,
	acc *streamAccumulator,
	onEvent func(AgentEvent),
) error {
	var chunk sseChunk
	if err := json.Unmarshal([]byte(raw), &chunk); err != nil {
		return &AgentError{
			Kind:    ErrorProtocol,
			Message: "invalid SSE JSON frame",
			Err:     err,
		}
	}
	if chunk.Error != nil {
		agentErr, _ := classifyErrorPayload(http.StatusOK, chunk.Error, c.cfg.APIKey)
		return agentErr
	}

	for _, choice := range chunk.Choices {
		if choice.Delta.Content != "" {
			acc.content.WriteString(choice.Delta.Content)
			if onEvent != nil {
				onEvent(AgentEvent{
					Type:      EventChunk,
					SessionID: sessionID,
					Chunk: &Chunk{
						Stream: "assistant",
						Text:   choice.Delta.Content,
					},
				})
			}
		}
		for _, tc := range choice.Delta.ToolCalls {
			if err := acc.applyToolCallDelta(tc); err != nil {
				return err
			}
		}
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			acc.finishReason = *choice.FinishReason
		}
	}
	return nil
}

func readBoundedLine(br *bufio.Reader, maxBytes int) (string, error) {
	var buf []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(buf)+len(frag) > maxBytes {
			return "", &AgentError{
				Kind:    ErrorProtocol,
				Message: "SSE frame exceeds maximum allowed size",
			}
		}
		buf = append(buf, frag...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return string(buf), err
	}
}
