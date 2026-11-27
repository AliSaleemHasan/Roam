package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const ProblemContentType = "application/problem+json"

type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Code      string `json:"code"`
	RequestID string `json:"request_id"`
}

func WriteProblem(w http.ResponseWriter, status int, code, title, detail, reqID string) {
	if status <= 0 {
		status = http.StatusInternalServerError
	}

	code = strings.TrimSpace(code)
	if code == "" {
		code = problemCodeForStatus(status)
	}

	title = strings.TrimSpace(title)
	if title == "" {
		title = http.StatusText(status)
		if title == "" {
			title = "Error"
		}
	}

	detail = strings.TrimSpace(detail)
	if detail == "" {
		detail = title
	}

	slug := strings.ToLower(strings.ReplaceAll(code, "_", "-"))
	p := Problem{
		Type:      "https://roam.dev/problems/" + slug,
		Title:     title,
		Status:    status,
		Detail:    detail,
		Code:      code,
		RequestID: strings.TrimSpace(reqID),
	}

	payload, err := json.Marshal(p)
	if err != nil {
		payload = []byte(`{"type":"https://roam.dev/problems/internal-error","title":"Internal Server Error","status":500,"detail":"failed to encode error response","code":"INTERNAL_ERROR","request_id":""}`)
		status = http.StatusInternalServerError
	}

	w.Header().Set("Content-Type", ProblemContentType)
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

func problemCodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE"
	case http.StatusTooManyRequests:
		return "TOO_MANY_REQUESTS"
	case http.StatusInternalServerError:
		return "INTERNAL_ERROR"
	default:
		return fmt.Sprintf("HTTP_%d", status)
	}
}
