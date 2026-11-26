package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpenAIClient_StreamSSEChunks(t *testing.T) {
	var gotAuth string
	var gotPath string
	var gotStream bool
	var gotModel string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path

		var body struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotModel = body.Model
		gotStream = body.Stream

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		frames := []string{
			`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello "},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"roam"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"!"},"finish_reason":"stop"}]}`,
		}
		for _, frame := range frames {
			fmt.Fprintf(w, "data: %s\n\n", frame)
			flusher.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
		APIKey:  "test-api-key",
	})

	var events []AgentEvent
	res, err := client.StreamChat(context.Background(), ChatCompletionRequest{
		SessionID: "sess-sse-1",
		Model:     "gpt-4o-mini",
		Messages:  []ChatMessage{{Role: "user", Content: "Say hi"}},
	}, func(ev AgentEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("StreamChat returned unexpected error: %v", err)
	}

	if gotPath != "/v1/chat/completions" {
		t.Fatalf("request path = %q, want %q", gotPath, "/v1/chat/completions")
	}
	if gotAuth != "Bearer test-api-key" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer test-api-key")
	}
	if !gotStream {
		t.Fatalf("expected request body stream=true")
	}
	if gotModel != "gpt-4o-mini" {
		t.Fatalf("request model = %q, want %q", gotModel, "gpt-4o-mini")
	}

	wantTexts := []string{"Hello ", "roam", "!"}
	if len(events) != len(wantTexts) {
		t.Fatalf("got %d events, want %d: %+v", len(events), len(wantTexts), events)
	}
	for i, want := range wantTexts {
		ev := events[i]
		if ev.Type != EventChunk {
			t.Fatalf("event[%d].Type = %q, want %q", i, ev.Type, EventChunk)
		}
		if ev.SessionID != "sess-sse-1" {
			t.Fatalf("event[%d].SessionID = %q, want %q", i, ev.SessionID, "sess-sse-1")
		}
		if ev.Chunk == nil || ev.Chunk.Stream != "assistant" || ev.Chunk.Text != want {
			t.Fatalf("event[%d].Chunk = %+v, want stream=assistant text=%q", i, ev.Chunk, want)
		}
	}
	if res == nil || res.Content != "Hello roam!" || res.FinishReason != "stop" {
		t.Fatalf("StreamResult = %+v, want content=%q finish_reason=%q", res, "Hello roam!", "stop")
	}
}

func TestOpenAIClient_RetryTransient5xx(t *testing.T) {
	t.Run("succeeds after two 503 responses", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := attempts.Add(1)
			if n <= 2 {
				http.Error(w, `{"error":{"message":"service unavailable"}}`, http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"recovered\"},\"finish_reason\":\"stop\"}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
		defer srv.Close()

		client := NewOpenAIClient(OpenAIClientConfig{
			BaseURL:        srv.URL + "/v1",
			MaxRetries:     2,
			RetryBaseDelay: time.Millisecond,
		})

		res, err := client.StreamChat(context.Background(), ChatCompletionRequest{
			SessionID: "sess-retry-ok",
			Model:     "llama3",
			Messages:  []ChatMessage{{Role: "user", Content: "ping"}},
		}, nil)
		if err != nil {
			t.Fatalf("StreamChat returned unexpected error: %v", err)
		}
		if got := attempts.Load(); got != 3 {
			t.Fatalf("attempts = %d, want 3 (1 initial + 2 retries)", got)
		}
		if res == nil || res.Content != "recovered" {
			t.Fatalf("StreamResult = %+v, want content=%q", res, "recovered")
		}
	})

	t.Run("stops after max two retries and classifies as NETWORK_ERROR", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			http.Error(w, `{"error":{"message":"upstream overloaded"}}`, http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		client := NewOpenAIClient(OpenAIClientConfig{
			BaseURL:        srv.URL + "/v1",
			MaxRetries:     2,
			RetryBaseDelay: time.Millisecond,
		})

		_, err := client.StreamChat(context.Background(), ChatCompletionRequest{
			SessionID: "sess-retry-fail",
			Model:     "llama3",
			Messages:  []ChatMessage{{Role: "user", Content: "ping"}},
		}, nil)
		if err == nil {
			t.Fatalf("expected error after exhausting retries, got nil")
		}
		if got := attempts.Load(); got != 3 {
			t.Fatalf("attempts = %d, want 3 (1 initial + max 2 retries)", got)
		}
		var agentErr *AgentError
		if !errors.As(err, &agentErr) {
			t.Fatalf("expected *AgentError, got %T (%v)", err, err)
		}
		if agentErr.Kind != ErrorNetwork {
			t.Fatalf("AgentError.Kind = %q, want %q", agentErr.Kind, ErrorNetwork)
		}
	})
}

func TestOpenAIClient_ClassifyErrorsNoRetry(t *testing.T) {
	cases := []struct {
		name       string
		statusCode int
		body       string
		wantKind   ErrorKind
	}{
		{
			name:       "401 unauthorized",
			statusCode: http.StatusUnauthorized,
			body:       `{"error":{"type":"invalid_request_error","message":"invalid api key"}}`,
			wantKind:   ErrorAuth,
		},
		{
			name:       "403 forbidden",
			statusCode: http.StatusForbidden,
			body:       `{"error":{"type":"permission_error","message":"forbidden"}}`,
			wantKind:   ErrorAuth,
		},
		{
			name:       "429 rate limited",
			statusCode: http.StatusTooManyRequests,
			body:       `{"error":{"type":"rate_limit_error","code":"rate_limit_exceeded","message":"rate limit reached"}}`,
			wantKind:   ErrorRateLimited,
		},
		{
			name:       "429 insufficient quota",
			statusCode: http.StatusTooManyRequests,
			body:       `{"error":{"type":"insufficient_quota","code":"insufficient_quota","message":"You exceeded your current quota"}}`,
			wantKind:   ErrorRateLimited,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewOpenAIClient(OpenAIClientConfig{
				BaseURL:        srv.URL + "/v1",
				APIKey:         "bad-key",
				MaxRetries:     2,
				RetryBaseDelay: time.Millisecond,
			})

			_, err := client.StreamChat(context.Background(), ChatCompletionRequest{
				SessionID: "sess-err",
				Model:     "gpt-4o",
				Messages:  []ChatMessage{{Role: "user", Content: "hi"}},
			}, nil)
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("attempts = %d, want 1 (zero retries on %s)", got, tc.name)
			}
			var agentErr *AgentError
			if !errors.As(err, &agentErr) {
				t.Fatalf("expected *AgentError, got %T (%v)", err, err)
			}
			if agentErr.Kind != tc.wantKind {
				t.Fatalf("AgentError.Kind = %q, want %q", agentErr.Kind, tc.wantKind)
			}
		})
	}
}

func TestOpenAIClient_FinishReasonLengthReturnsTokenLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial answer\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"length\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL: srv.URL + "/v1",
	})

	var streamed strings.Builder
	_, err := client.StreamChat(context.Background(), ChatCompletionRequest{
		SessionID: "sess-length",
		Model:     "gpt-4o",
		Messages:  []ChatMessage{{Role: "user", Content: "write a book"}},
	}, func(ev AgentEvent) {
		if ev.Type == EventChunk && ev.Chunk != nil {
			streamed.WriteString(ev.Chunk.Text)
		}
	})
	if err == nil {
		t.Fatalf("expected TOKEN_LIMIT error on finish_reason=length, got nil")
	}
	if streamed.String() != "partial answer" {
		t.Fatalf("streamed partial text = %q, want %q", streamed.String(), "partial answer")
	}
	var agentErr *AgentError
	if !errors.As(err, &agentErr) {
		t.Fatalf("expected *AgentError, got %T (%v)", err, err)
	}
	if agentErr.Kind != ErrorTokenLimit {
		t.Fatalf("AgentError.Kind = %q, want %q", agentErr.Kind, ErrorTokenLimit)
	}
}

func TestOpenAIClient_IdleStreamTimeout(t *testing.T) {
	unblock := make(chan struct{})
	defer close(unblock)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"start\"},\"finish_reason\":null}]}\n\n")
		flusher.Flush()
		select {
		case <-unblock:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	client := NewOpenAIClient(OpenAIClientConfig{
		BaseURL:        srv.URL + "/v1",
		IdleTimeout:    80 * time.Millisecond,
		MaxRetries:     0,
		RetryBaseDelay: time.Millisecond,
	})

	start := time.Now()
	_, err := client.StreamChat(context.Background(), ChatCompletionRequest{
		SessionID: "sess-idle",
		Model:     "gpt-4o",
		Messages:  []ChatMessage{{Role: "user", Content: "hang"}},
	}, nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatalf("expected idle timeout error, got nil")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("idle timeout took too long: %v", elapsed)
	}
	var agentErr *AgentError
	if !errors.As(err, &agentErr) {
		t.Fatalf("expected *AgentError, got %T (%v)", err, err)
	}
	if agentErr.Kind != ErrorNetwork {
		t.Fatalf("AgentError.Kind = %q, want %q", agentErr.Kind, ErrorNetwork)
	}
}

func TestOpenAIAudio_InputAudioEncodingAndTextOnlyRejection(t *testing.T) {
	rawAudio := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	wantBase64 := base64.StdEncoding.EncodeToString(rawAudio)

	t.Run("audio-capable model attaches input_audio payload", func(t *testing.T) {
		msg, err := BuildAudioUserMessage(true, "summarize this clip", AudioInput{
			Data:   rawAudio,
			Format: "wav",
		})
		if err != nil {
			t.Fatalf("BuildAudioUserMessage(true) returned unexpected error: %v", err)
		}

		var received struct {
			Messages []struct {
				Role    string        `json:"role"`
				Content []ContentPart `json:"content"`
			} `json:"messages"`
		}

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"heard you\"},\"finish_reason\":\"stop\"}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
		defer srv.Close()

		client := NewOpenAIClient(OpenAIClientConfig{
			BaseURL:       srv.URL + "/v1",
			SupportsAudio: true,
		})

		res, err := client.StreamChat(context.Background(), ChatCompletionRequest{
			SessionID: "sess-audio",
			Model:     "gpt-4o-audio-preview",
			Messages:  []ChatMessage{msg},
		}, nil)
		if err != nil {
			t.Fatalf("StreamChat with audio failed: %v", err)
		}
		if res == nil || res.Content != "heard you" {
			t.Fatalf("StreamResult = %+v, want content=%q", res, "heard you")
		}
		if len(received.Messages) != 1 || received.Messages[0].Role != "user" {
			t.Fatalf("received messages = %+v, want 1 user message", received.Messages)
		}

		var sawText, sawAudio bool
		for _, part := range received.Messages[0].Content {
			switch part.Type {
			case "text":
				if part.Text == "summarize this clip" {
					sawText = true
				}
			case "input_audio":
				if part.InputAudio != nil && part.InputAudio.Data == wantBase64 && part.InputAudio.Format == "wav" {
					sawAudio = true
				}
			}
		}
		if !sawText {
			t.Fatalf("expected text content part in request, got %+v", received.Messages[0].Content)
		}
		if !sawAudio {
			t.Fatalf("expected input_audio content part with base64=%q format=wav, got %+v", wantBase64, received.Messages[0].Content)
		}
	})

	t.Run("text-only model rejects audio input with clear error", func(t *testing.T) {
		_, err := BuildAudioUserMessage(false, "summarize this clip", AudioInput{
			Data:   rawAudio,
			Format: "wav",
		})
		if err == nil {
			t.Fatalf("expected error for text-only model, got nil")
		}
		if !strings.Contains(strings.ToLower(err.Error()), "audio") {
			t.Fatalf("expected clear error mentioning audio support, got %q", err.Error())
		}
	})
}
