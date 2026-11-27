package server

import "net/http"

// ProblemContentType is the RFC 9457 media type for HTTP API error responses.
const ProblemContentType = "application/problem+json"

// Problem represents an RFC 9457 Problem Details document.
type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Code      string `json:"code"`
	RequestID string `json:"request_id"`
}

// WriteProblem writes an RFC 9457 application/problem+json response.
func WriteProblem(w http.ResponseWriter, status int, code, title, detail, reqID string) {
	// Stub for TDD Red phase.
}
