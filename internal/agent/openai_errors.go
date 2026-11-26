package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const maxErrorMessageChars = 512

type openAIErrorEnvelope struct {
	Error *openAIErrorPayload `json:"error"`
}

type openAIErrorPayload struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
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
