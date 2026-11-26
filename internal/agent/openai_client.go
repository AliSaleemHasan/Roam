package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	DefaultOpenAIConnectTimeout = 15 * time.Second
	DefaultOpenAIIdleTimeout    = 90 * time.Second
	DefaultOpenAIMaxRetries     = 2

	defaultRetryBaseDelay = 250 * time.Millisecond
	maxRetryDelay         = 5 * time.Second
	maxErrorBodyBytes     = 64 * 1024
	maxSSELineBytes       = 4 * 1024 * 1024
	maxErrorMessageChars  = 512
)

// OpenAIClientConfig configures an OpenAI-compatible /chat/completions streaming client.
type OpenAIClientConfig struct {
	BaseURL        string
	APIKey         string
	SupportsAudio  bool
	HTTPClient     *http.Client
	ConnectTimeout time.Duration
	IdleTimeout    time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
}

// ToolCallFunction carries a streamed or completed tool call name and JSON arguments.
type ToolCallFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// ToolCall represents an OpenAI-compatible tool call entry on an assistant message.
type ToolCall struct {
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"`
	Function ToolCallFunction `json:"function"`
}

// ChatMessage is an OpenAI-compatible chat message supporting text, multimodal parts, and tool calls.
type ChatMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ChatCompletionRequest is the request payload for streaming chat completions.
type ChatCompletionRequest struct {
	SessionID string        `json:"-"`
	Model     string        `json:"model"`
	Messages  []ChatMessage `json:"messages"`
	Tools     []any         `json:"tools,omitempty"`
	Stream    bool          `json:"stream"`
}

// StreamResult summarizes the completed assistant turn from an SSE stream.
type StreamResult struct {
	Content      string
	FinishReason string
	ToolCalls    []ToolCall
}

// OpenAIClient streams chat completions from any OpenAI-compatible HTTP endpoint.
type OpenAIClient struct {
	cfg        OpenAIClientConfig
	httpClient *http.Client
}

// NewOpenAIClient creates an OpenAIClient with the supplied configuration.
func NewOpenAIClient(cfg OpenAIClientConfig) *OpenAIClient {
	connectTimeout := cfg.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = DefaultOpenAIConnectTimeout
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		transport := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   connectTimeout,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   connectTimeout,
			ExpectContinueTimeout: 1 * time.Second,
			ResponseHeaderTimeout: connectTimeout,
		}
		httpClient = &http.Client{Transport: transport}
	}

	return &OpenAIClient{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

// StreamChat executes a streaming chat completion request and emits normalized AgentEvents.
func (c *OpenAIClient) StreamChat(ctx context.Context, req ChatCompletionRequest, onEvent func(AgentEvent)) (*StreamResult, error) {
	endpoint, err := buildChatCompletionsURL(c.cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if !c.cfg.SupportsAudio && messagesContainAudio(req.Messages) {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "selected model does not support audio input",
		}
	}

	req.Stream = true
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed to encode chat completion request",
			Err:     err,
		}
	}

	maxRetries := c.maxRetries()
	baseDelay := c.cfg.RetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = defaultRetryBaseDelay
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			if err := waitBackoff(ctx, backoffWithJitter(baseDelay, attempt)); err != nil {
				return nil, err
			}
		}

		res, err, retryable := c.doStreamAttempt(ctx, endpoint, payload, req.SessionID, onEvent)
		if err == nil {
			return res, nil
		}
		if !retryable || attempt == maxRetries {
			return res, err
		}
		lastErr = err
	}

	return nil, lastErr
}

func (c *OpenAIClient) maxRetries() int {
	if c.cfg.MaxRetries < 0 {
		return 0
	}
	if c.cfg.MaxRetries == 0 {
		return DefaultOpenAIMaxRetries
	}
	return c.cfg.MaxRetries
}

func (c *OpenAIClient) idleTimeout() time.Duration {
	if c.cfg.IdleTimeout <= 0 {
		return DefaultOpenAIIdleTimeout
	}
	return c.cfg.IdleTimeout
}

func (c *OpenAIClient) doStreamAttempt(
	ctx context.Context,
	endpoint string,
	payload []byte,
	sessionID string,
	onEvent func(AgentEvent),
) (*StreamResult, error, bool) {
	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, &AgentError{
			Kind:    ErrorProtocol,
			Message: "failed to construct HTTP request",
			Err:     err,
		}, false
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey := strings.TrimSpace(c.cfg.APIKey); apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, classifyContextError(ctx.Err()), false
		}
		return nil, &AgentError{
			Kind:    ErrorNetwork,
			Message: sanitizeErrorMessage(err.Error(), c.cfg.APIKey),
		}, true
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		agentErr, retryable := classifyHTTPError(resp.StatusCode, body, c.cfg.APIKey)
		return nil, agentErr, retryable
	}

	res, err := c.readSSEStream(ctx, cancelReq, resp.Body, sessionID, onEvent)
	return res, err, false
}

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

type openAIErrorEnvelope struct {
	Error *openAIErrorPayload `json:"error"`
}

type openAIErrorPayload struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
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

func (a *streamAccumulator) applyToolCallDelta(tc sseToolCallDelta) {
	if tc.Index < 0 {
		return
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

	flush := func() (done bool, err error) {
		if len(dataLines) == 0 {
			return false, nil
		}
		raw := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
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
			acc.applyToolCallDelta(tc)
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

func buildChatCompletionsURL(baseURL string) (string, error) {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return "", &AgentError{
			Kind:    ErrorProtocol,
			Message: "openai base URL is required",
		}
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed, nil
	}
	return trimmed + "/chat/completions", nil
}

func classifyHTTPError(statusCode int, body []byte, apiKey string) (*AgentError, bool) {
	var env openAIErrorEnvelope
	_ = json.Unmarshal(body, &env)
	if env.Error != nil {
		return classifyErrorPayload(statusCode, env.Error, apiKey)
	}

	msg := sanitizeErrorMessage(strings.TrimSpace(string(body)), apiKey)
	if msg == "" {
		msg = http.StatusText(statusCode)
	}
	return classifyStatus(statusCode, msg)
}

func classifyErrorPayload(statusCode int, payload *openAIErrorPayload, apiKey string) (*AgentError, bool) {
	errType := strings.ToLower(strings.TrimSpace(payload.Type))
	errCode := strings.ToLower(strings.TrimSpace(stringifyErrorCode(payload.Code)))
	msg := sanitizeErrorMessage(strings.TrimSpace(payload.Message), apiKey)
	if msg == "" {
		msg = http.StatusText(statusCode)
	}

	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return &AgentError{Kind: ErrorAuth, Message: msg}, false
	case statusCode == http.StatusTooManyRequests ||
		errType == "insufficient_quota" ||
		errCode == "insufficient_quota" ||
		errType == "rate_limit_error" ||
		errCode == "rate_limit_exceeded":
		return &AgentError{Kind: ErrorRateLimited, Message: msg}, false
	case errCode == "context_length_exceeded" || errCode == "max_tokens_exceeded":
		return &AgentError{Kind: ErrorTokenLimit, Message: msg}, false
	default:
		return classifyStatus(statusCode, msg)
	}
}

func classifyStatus(statusCode int, msg string) (*AgentError, bool) {
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return &AgentError{Kind: ErrorAuth, Message: msg}, false
	case statusCode == http.StatusTooManyRequests:
		return &AgentError{Kind: ErrorRateLimited, Message: msg}, false
	case statusCode == http.StatusRequestTimeout || (statusCode >= 500 && statusCode <= 599):
		return &AgentError{Kind: ErrorNetwork, Message: msg}, true
	default:
		return &AgentError{Kind: ErrorProtocol, Message: msg}, false
	}
}

func classifyContextError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &AgentError{
			Kind:    ErrorNetwork,
			Message: "request deadline exceeded",
			Err:     err,
		}
	}
	return &AgentError{
		Kind:    ErrorUserStopped,
		Message: "request canceled",
		Err:     err,
	}
}

func stringifyErrorCode(code any) string {
	switch v := code.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%.0f", v)
	default:
		return ""
	}
}

func sanitizeErrorMessage(msg, apiKey string) string {
	if key := strings.TrimSpace(apiKey); key != "" {
		msg = strings.ReplaceAll(msg, key, "[REDACTED]")
	}
	if len(msg) > maxErrorMessageChars {
		msg = msg[:maxErrorMessageChars]
	}
	return msg
}

func backoffWithJitter(base time.Duration, attempt int) time.Duration {
	shift := attempt - 1
	if shift < 0 {
		shift = 0
	}
	delay := base
	for i := 0; i < shift; i++ {
		if delay >= maxRetryDelay/2 {
			delay = maxRetryDelay
			break
		}
		delay *= 2
	}
	if delay > maxRetryDelay {
		delay = maxRetryDelay
	}
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

func waitBackoff(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return classifyContextError(ctx.Err())
	case <-timer.C:
		return nil
	}
}
